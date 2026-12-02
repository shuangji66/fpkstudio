package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fpkstudio/internal/fnpack"
)

// maxCertFileBytes 是单个证书 / 私钥文件的上限。
//
// fnpack 自己也会拒超过 1 MiB 的文件；在这里先挡一道，免得把几百 MB 的东西写进
// 数据目录再让它报错。
const maxCertFileBytes = 1 << 20

// maxCertUploadBytes 是一次证书导入请求体的上限（两个文件 + multipart 开销）。
const maxCertUploadBytes = 4 << 20

// signSnapshot 是签名打包的完整状态：开关 + 本地证书。
type signSnapshot struct {
	Enabled bool              `json:"enabled"`
	Cert    fnpack.CertStatus `json:"cert"`
}

func (s *Server) signSnapshot(ctx context.Context) signSnapshot {
	st, err := s.fn.CertStatus(ctx)
	if err != nil && st.Message == "" {
		st.Message = err.Error()
	}
	return signSnapshot{Enabled: s.prj.Sign(), Cert: st}
}

// handleSign 读写签名打包开关。
//
// 和目录设置分开放：目录设置要过管理员 / 授权目录那两道校验，而签名开关只是本机
// 打包行为，改它不改变应用的读写范围。
func (s *Server) handleSign(w http.ResponseWriter, r *http.Request) error {
	switch r.Method {
	case http.MethodGet:
		return writeJSON(w, s.signSnapshot(r.Context()))
	case http.MethodPut, http.MethodPost:
		var req struct {
			Enabled *bool `json:"enabled"`
		}
		if err := decodeJSON(r, &req); err != nil {
			return err
		}
		if req.Enabled == nil {
			return badRequest("缺少 enabled")
		}
		// 先落盘再改内存：Save 失败时运行中的开关和 state.json 至少是一致的，
		// 不会出现「这次打包签了名，重启之后又变回 --nosign」。
		if err := s.state.SetSign(*req.Enabled); err != nil {
			return internal("保存签名打包设置失败: %v", err)
		}
		s.prj.SetSign(*req.Enabled)
		if *req.Enabled {
			s.log.Infof("签名打包已开启")
		} else {
			s.log.Infof("签名打包已关闭，打包时使用 --nosign")
		}
		return writeJSON(w, s.signSnapshot(r.Context()))
	default:
		return fail(http.StatusMethodNotAllowed, "不支持的方法")
	}
}

// handleCertImport 导入开发者私钥与证书。
//
// 浏览器拿不到用户本机的绝对路径，所以走 multipart 上传：后端把两份文件写到数据
// 目录下的临时目录，再用绝对路径调 `fnpack cert import -key … -crt …`，结束后删掉
// 临时目录。证书本身由 fnpack 存到它自己的配置目录（通常是
// `$HOME/.config/fnpack/certificates/`），不在我们这里留副本。
func (s *Server) handleCertImport(w http.ResponseWriter, r *http.Request) error {
	if err := requireMethods(r, http.MethodPost); err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxCertUploadBytes)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		if tooLargeErr(err) {
			return fail(http.StatusRequestEntityTooLarge, "证书文件过大（上限 %d MiB）", maxCertUploadBytes>>20)
		}
		return badRequest("解析上传失败: %v", err)
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	keyFile, _, err := r.FormFile("key")
	if err != nil {
		return badRequest("缺少开发者私钥（key）")
	}
	defer keyFile.Close()
	crtFile, _, err := r.FormFile("crt")
	if err != nil {
		return badRequest("缺少开发者证书（crt）")
	}
	defer crtFile.Close()

	dir := filepath.Join(s.cfg.TmpDir, fmt.Sprintf("cert-import-%d", time.Now().UnixNano()))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return internal("创建证书临时目录失败: %v", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return internal("设置证书临时目录权限失败: %v", err)
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			s.log.Warnf("清理证书临时目录失败: %v", err)
		}
	}()

	keyPath := filepath.Join(dir, "developer.key")
	if err := writeCertUpload(keyFile, keyPath, 0o600); err != nil {
		return badRequest("读取开发者私钥失败: %v", err)
	}
	crtPath := filepath.Join(dir, "developer.crt")
	if err := writeCertUpload(crtFile, crtPath, 0o644); err != nil {
		return badRequest("读取开发者证书失败: %v", err)
	}

	out, err := s.fn.CertImport(r.Context(), keyPath, crtPath)
	if err != nil {
		// fnpack 的报错格式是 `Error: …`，和 create 的失败行一样能用 FailureReason
		// 取出来；取不到时退回首行，别把整段 usage 灌给用户。
		reason := fnpack.FailureReason(out)
		if reason == "" {
			reason = firstNonEmptyLine(out)
		}
		if reason == "" {
			return internal("导入证书失败: %v", err)
		}
		return badRequest("导入证书失败：%s", reason)
	}

	s.log.Infof("已导入开发者证书")
	return writeJSON(w, s.signSnapshot(r.Context()))
}

// handleCertClear 删除本地开发者证书与私钥，重置成「未导入」。
func (s *Server) handleCertClear(w http.ResponseWriter, r *http.Request) error {
	if err := requireMethods(r, http.MethodPost); err != nil {
		return err
	}
	st, err := s.fn.CertClear(r.Context())
	if err != nil {
		return internal("清除证书失败: %v", err)
	}
	s.log.Infof("已清除开发者证书")
	return writeJSON(w, signSnapshot{Enabled: s.prj.Sign(), Cert: st})
}

// writeCertUpload 把上传的一份证书文件写到沙箱外的临时路径。
//
// 必须显式 chmod：飞牛卷上 O_CREAT 的 mode 会被忽略，私钥落成 0644 的话 fnpack
// 可能拒绝导入（它会检查私钥权限）。
func writeCertUpload(src io.Reader, path string, mode os.FileMode) error {
	data, err := io.ReadAll(io.LimitReader(src, maxCertFileBytes+1))
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return fmt.Errorf("文件为空")
	}
	if len(data) > maxCertFileBytes {
		return fmt.Errorf("文件超过 %d MiB", maxCertFileBytes>>20)
	}
	if err := os.WriteFile(path, data, mode); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}

func firstNonEmptyLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}
