package fnpack

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"fpkstudio/internal/config"
	"fpkstudio/internal/logging"
)

// 真实的 `fnpack cert status` 输出（已导入证书时）。
const readyCertStatus = `Developer certificate is ready.

Subject:
  CN: Test Developer
  O: fnOS

Issuer:
  CN: Test Developer

Validity:
  Not Before: 2026-12-02
  Not After:  2099-01-01

Fingerprint:
  SHA256: A7:1D:29:BE:59:B2:60:4A:AF:CF:1C:65:CC:36:B1:56:F4:D0:D3:23:8E:E9:EF:5A:52:D4:47:44:EC:B3:16:95

Files:
  Key:   /home/dev/.config/fnpack/certificates/developer.key
  Cert:  /home/dev/.config/fnpack/certificates/developer.crt
`

func TestParseCertStatusReady(t *testing.T) {
	st := ParseCertStatus(readyCertStatus)
	if !st.Configured || !st.Valid {
		t.Fatalf("已导入且未过期的证书应当可用: %#v", st)
	}
	if st.SubjectCN != "Test Developer" || st.SubjectO != "fnOS" {
		t.Errorf("主题解析错了: %#v", st)
	}
	if st.IssuerCN != "Test Developer" {
		t.Errorf("颁发者解析错了: %#v", st)
	}
	if st.NotBefore != "2026-12-02" || st.NotAfter != "2099-01-01" {
		t.Errorf("有效期解析错了: %#v", st)
	}
	if st.Fingerprint == "" || st.KeyFile == "" || st.CertFile == "" {
		t.Errorf("指纹 / 文件路径没解析出来: %#v", st)
	}
}

func TestParseCertStatusNotConfigured(t *testing.T) {
	out := `Developer certificate is not configured.

Files:
  Key:   missing
  Cert:  missing

Run:
  fnpack cert import -key ./developer.key -crt ./developer.crt
`
	st := ParseCertStatus(out)
	if st.Configured || st.Valid {
		t.Fatalf("没有证书时不该判成可用: %#v", st)
	}
	if st.Message != "Developer certificate is not configured." {
		t.Errorf("Message = %q", st.Message)
	}
}

// 证书文件还在、但有效期已经过去：status 的结论行可能仍是 ready，判据要落到
// Not After 上，否则界面会显示「已导入」而打包时才失败。
func TestParseCertStatusExpired(t *testing.T) {
	out := `Developer certificate is ready.

Validity:
  Not Before: 2001-01-01
  Not After:  2002-01-01

Files:
  Key:   /home/dev/.config/fnpack/certificates/developer.key
  Cert:  /home/dev/.config/fnpack/certificates/developer.crt
`
	st := ParseCertStatus(out)
	if !st.Configured {
		t.Fatalf("文件存在时应当判成已导入: %#v", st)
	}
	if !st.Expired || st.Valid {
		t.Fatalf("过期证书不该判成可用: %#v", st)
	}
}

// 有些版本在证书存在但不可用时不会打 ready，只列文件；文件路径不是 missing 时
// 仍然要认成「已导入」（界面能显示原因），但「不能用于签名」这句话要照它说的算。
func TestParseCertStatusFilesWithoutReadyLine(t *testing.T) {
	out := `Certificate is not valid for app signing.

Files:
  Key:   /home/dev/.config/fnpack/certificates/developer.key
  Cert:  /home/dev/.config/fnpack/certificates/developer.crt
`
	st := ParseCertStatus(out)
	if !st.Configured {
		t.Fatalf("文件存在时应当判成已导入: %#v", st)
	}
	if st.Valid {
		t.Fatalf("status 明说不能用于签名时不该判成可用: %#v", st)
	}
}

// 清除证书：按 status 报的路径删掉 key / crt，删完状态回到「未导入」。
func TestCertClearRemovesKeyAndCert(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	certDir := filepath.Join(dir, "fnpack", "certificates")
	if err := os.MkdirAll(certDir, 0o700); err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(certDir, "developer.key")
	crt := filepath.Join(certDir, "developer.crt")
	for _, p := range []string{key, crt} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	c := newTestClient(t, fakeCertFnpack(t, certDir))
	st, err := c.CertClear(context.Background())
	if err != nil {
		t.Fatalf("CertClear 失败: %v", err)
	}
	if st.Configured || st.Valid {
		t.Errorf("清除后不该还是已导入: %#v", st)
	}
	for _, p := range []string{key, crt} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s 没有被删掉: %v", filepath.Base(p), err)
		}
	}
}

// status 报的路径不在 fnpack 证书目录里时拒绝删除——这份路径来自子进程输出，
// 不能拿它决定删哪个文件。
func TestCertClearRejectsPathOutsideCertDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	outside := filepath.Join(t.TempDir(), "developer.key")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	c := newTestClient(t, fakeStatusOnly(t, outside))
	if _, err := c.CertClear(context.Background()); err == nil {
		t.Fatal("证书路径在证书目录之外时应当拒绝")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("目录外的文件被删了: %v", err)
	}
}

func newTestClient(t *testing.T, bin string) *Client {
	t.Helper()
	cfg := &config.Config{
		DataDir:   t.TempDir(),
		TmpDir:    t.TempDir(),
		FnpackBin: bin,
	}
	log, err := logging.New("", "error", 10)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	return New(cfg, log)
}

// fakeCertFnpack 的 cert status 按「文件在不在」回答，用来验证删完之后的状态。
func fakeCertFnpack(t *testing.T, certDir string) string {
	t.Helper()
	script := `#!/bin/sh
if [ "$1" = "cert" ] && [ "$2" = "status" ]; then
  if [ -f "` + certDir + `/developer.key" ]; then
    echo "Developer certificate is ready."
    echo
    echo "Validity:"
    echo "  Not Before: 2020-01-01"
    echo "  Not After:  2099-01-01"
    echo
    echo "Files:"
    echo "  Key:   ` + certDir + `/developer.key"
    echo "  Cert:  ` + certDir + `/developer.crt"
  else
    echo "Developer certificate is not configured."
  fi
fi
exit 0
`
	return writeFakeFnpack(t, script)
}

// fakeStatusOnly 只报一个 Key 路径（用来测越界拒绝）。
func fakeStatusOnly(t *testing.T, keyPath string) string {
	t.Helper()
	script := `#!/bin/sh
if [ "$1" = "cert" ] && [ "$2" = "status" ]; then
  echo "Developer certificate is ready."
  echo
  echo "Files:"
  echo "  Key:   ` + keyPath + `"
  echo "  Cert:  ` + keyPath + `"
fi
exit 0
`
	return writeFakeFnpack(t, script)
}

func writeFakeFnpack(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fnpack")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
