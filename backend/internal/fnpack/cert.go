package fnpack

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fpkstudio/internal/logging"
)

// CertStatus 是 `fnpack cert status` 的结构化结果。
//
// fnpack 没有 `--json`，状态只能用它的英文输出解析。这里不追求覆盖它全部措辞：
// 判「能不能签名」只需要两件事——有没有导入、有没有过期；其余字段（主题、指纹）
// 只是给用户看一眼「导入的是哪张证书」。
type CertStatus struct {
	// Configured 表示本地已经导入了证书（fnpack 说 ready）。
	Configured bool `json:"configured"`
	// Valid 表示现在真的能用来签名：已导入且没有过期。
	Valid   bool   `json:"valid"`
	Message string `json:"message"`

	SubjectCN string `json:"subjectCN"`
	SubjectO  string `json:"subjectO"`
	IssuerCN  string `json:"issuerCN"`

	// NotBefore / NotAfter 是 fnpack 打印的日期（2006-01-02），不是时间戳。
	NotBefore string `json:"notBefore"`
	NotAfter  string `json:"notAfter"`
	Expired   bool   `json:"expired"`

	Fingerprint string `json:"fingerprint"`
	KeyFile     string `json:"keyFile"`
	CertFile    string `json:"certFile"`
}

// CertStatus 读取本地开发者证书状态。
//
// 状态探测失败（fnpack 不在、HOME 没定义…）也返回一个带 Message 的结果：界面上
// 「证书不可用」和「查不了证书」都要能说清楚，而不是只弹一句 internal error。
func (c *Client) CertStatus(ctx context.Context) (CertStatus, error) {
	// 空 level = 不进日志（见 Client.run 的说明）。
	out, err := c.run(ctx, c.cfg.DataDir, logging.SourceFnpack, "", "cert", "status")
	st := ParseCertStatus(out)
	if err != nil && st.Message == "" {
		st.Message = err.Error()
	}
	return st, err
}

// CertImport 导入（或更新）本地开发者证书。
//
// 两个文件都必须存在且可读：fnpack 自己会校验格式、RSA 位数、用途与是否匹配，
// 这里不重复实现那套判据，只负责把路径传过去并把它的错误带回来。
func (c *Client) CertImport(ctx context.Context, keyPath, crtPath string) (string, error) {
	args := []string{"cert", "import"}
	if keyPath != "" {
		args = append(args, "-key", keyPath)
	}
	if crtPath != "" {
		args = append(args, "-crt", crtPath)
	}
	return c.Run(ctx, c.cfg.DataDir, logging.SourceFnpack, args...)
}

// CertClear 删除本地开发者私钥与证书，把签名状态恢复成「未导入」。
//
// fnpack 没有 cert remove 之类的子命令，只能自己删文件。路径以 `cert status` 报的
// 为准（用户可能设了 XDG_CONFIG_HOME），但**必须落在 fnpack 的 certificates 目录里**：
// 这份路径来自子进程输出，不加限制等于让一段文本决定删哪个文件。
func (c *Client) CertClear(ctx context.Context) (CertStatus, error) {
	st, err := c.CertStatus(ctx)
	if err != nil {
		return st, err
	}

	dir, err := c.certDir()
	if err != nil {
		return st, err
	}
	keyPath := filepath.Join(dir, "developer.key")
	crtPath := filepath.Join(dir, "developer.crt")
	if p := st.KeyFile; p != "" && p != "missing" {
		if err := requireInside(dir, p); err != nil {
			return st, err
		}
		keyPath = p
	}
	if p := st.CertFile; p != "" && p != "missing" {
		if err := requireInside(dir, p); err != nil {
			return st, err
		}
		crtPath = p
	}

	for _, p := range []string{keyPath, crtPath} {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return st, fmt.Errorf("删除 %s 失败: %w", filepath.Base(p), err)
		}
	}
	// 删完重新问一次 fnpack，别拿删之前的状态糊弄界面。
	return c.CertStatus(ctx)
}

// certDir 是 fnpack 存放证书的目录，规则和它自己的 os.UserConfigDir 一致。
func (c *Client) certDir() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "fnpack", "certificates"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("无法确定 fnpack 配置目录：请设置 HOME 或 XDG_CONFIG_HOME")
	}
	return filepath.Join(home, ".config", "fnpack", "certificates"), nil
}

// requireInside 只允许删除证书目录里的普通文件。
func requireInside(dir, path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("证书路径不是绝对路径: %s", path)
	}
	if filepath.Clean(filepath.Dir(path)) != filepath.Clean(dir) {
		return fmt.Errorf("证书路径不在 fnpack 证书目录里: %s", path)
	}
	return nil
}

// ParseCertStatus 解析 `fnpack cert status` 的文本输出。
//
// 输出形如：
//
//	Developer certificate is ready.
//
//	Subject:
//	  CN: Test Developer
//	  O: fnOS
//
//	Validity:
//	  Not Before: 2026-12-02
//	  Not After:  2027-01-01
//
// 解析按「节名 + 缩进的键值」走，不依赖空行数量；以后 fnpack 多打一节也不会把
// 前面的字段挤掉。
func ParseCertStatus(output string) CertStatus {
	st := CertStatus{}
	lower := strings.ToLower(output)
	section := ""
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "Developer certificate is ready") {
			st.Configured = true
		}
		if st.Message == "" {
			st.Message = line
			// 第一行是结论，不是字段。
			continue
		}

		// 节名是「没有冒号、以 : 结尾」的行（Subject: / Validity: / Files:…）。
		if strings.HasSuffix(line, ":") && !strings.Contains(strings.TrimSuffix(line, ":"), ":") {
			section = strings.TrimSuffix(line, ":")
			continue
		}

		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch section {
		case "Subject":
			switch key {
			case "CN":
				st.SubjectCN = value
			case "O":
				st.SubjectO = value
			}
		case "Issuer":
			if key == "CN" {
				st.IssuerCN = value
			}
		case "Validity":
			switch key {
			case "Not Before":
				st.NotBefore = value
			case "Not After":
				st.NotAfter = value
			}
		case "Fingerprint":
			if key == "SHA256" {
				st.Fingerprint = value
			}
		case "Files":
			switch key {
			case "Key":
				st.KeyFile = value
			case "Cert":
				st.CertFile = value
			}
		}
	}

	// 文件路径不是 missing，说明本机确实有一份证书。有些版本的 status 会把
	// 「证书在、但已经不能用于签名」单独打一行，不写 ready；只认第一行会把它误判成
	// 「没导入」。
	if !strings.Contains(lower, "not configured") &&
		st.KeyFile != "" && st.KeyFile != "missing" &&
		st.CertFile != "" && st.CertFile != "missing" {
		st.Configured = true
	}
	st.Expired = expiredOn(st.NotAfter)
	// status 自己说「不能用于签名」时照它说的算：只靠日期判会把一张用途不对 /
	// 已被吊销的证书显示成可用。incomplete 是「私钥或证书缺一份」，同样不能签。
	invalid := strings.Contains(lower, "not valid for app signing") ||
		strings.Contains(lower, "incomplete")
	st.Valid = st.Configured && !st.Expired && !invalid
	return st
}

// expiredOn 判断 fnpack 打印的「Not After」日期是不是已经过去。
//
// 只到日粒度：证书在 Not After 当天仍然有效，所以拿「那天结束」比，而不是那天零点。
// 解析不了就当没过期——真正能不能签名由 fnpack build 决定，这里只是界面提示。
func expiredOn(day string) bool {
	if day == "" {
		return false
	}
	t, err := time.ParseInLocation("2006-01-02", day, time.Local)
	if err != nil {
		return false
	}
	return time.Now().After(t.Add(24 * time.Hour))
}
