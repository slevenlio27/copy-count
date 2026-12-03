package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		l, c string
		want bool
	}{
		{"0.3.1", "0.3.0", true}, {"0.10.0", "0.9.9", true}, {"1.0.0", "0.99.99", true},
		{"0.3.0", "0.3.0", false}, {"0.2.9", "0.3.0", false}, {"v0.4.0", "0.3.0", true},
		{"0.4.0", "dev", false}, {"basura", "0.3.0", false},
	}
	for _, c := range cases {
		if got := newer(c.l, c.c); got != c.want {
			t.Errorf("newer(%q,%q)=%v", c.l, c.c, got)
		}
	}
}

func tarGz(t *testing.T, name string, data []byte) []byte {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "LICENSE", Mode: 0o644, Size: 3, Typeflag: tar.TypeReg})
	tw.Write([]byte("MIT"))
	tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(data)), Typeflag: tar.TypeReg})
	tw.Write(data)
	tw.Close()
	gz.Close()
	return b.Bytes()
}

func zipOf(t *testing.T, name string, data []byte) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, _ := zw.Create(name)
	w.Write(data)
	zw.Close()
	return b.Bytes()
}

type fake struct {
	srv      *httptest.Server
	tag      string
	asset    string
	archive  []byte
	badSum   bool
	noSums   bool
	foreign  bool // el release apunta a otro dominio
	apiCalls int
}

func newFake(t *testing.T, tag, asset string, archive []byte) *fake {
	f := &fake{tag: tag, asset: asset, archive: archive}
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/o/r/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		f.apiCalls++
		base := f.srv.URL + "/dl/"
		if f.foreign {
			base = "https://evil.example/"
		}
		sums := fmt.Sprintf(`,{"name":"checksums.txt","browser_download_url":"%schecksums.txt"}`, base)
		if f.noSums {
			sums = ""
		}
		fmt.Fprintf(w, `{"tag_name":%q,"html_url":"https://github.com/o/r/releases/tag/%s","body":"notas","assets":[{"name":%q,"browser_download_url":"%s%s"}%s]}`,
			f.tag, f.tag, f.asset, base, f.asset, sums)
	})
	mux.HandleFunc("/dl/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		h := sha256.Sum256(f.archive)
		s := hex.EncodeToString(h[:])
		if f.badSum {
			s = strings.Repeat("0", 64)
		}
		fmt.Fprintf(w, "%s  %s\n%s  otro.tar.gz\n", s, f.asset, strings.Repeat("1", 64))
	})
	mux.HandleFunc("/dl/"+asset, func(w http.ResponseWriter, r *http.Request) { w.Write(f.archive) })
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fake) checker(t *testing.T, version, goos string) (*Checker, string) {
	dir := t.TempDir()
	name := "copy-count"
	if goos == "windows" {
		name += ".exe"
	}
	exe := filepath.Join(dir, name)
	os.WriteFile(exe, []byte("viejo"), 0o755)
	return &Checker{Version: version, Repo: "o/r", API: f.srv.URL, GOOS: goos, GOARCH: "amd64",
		Exe: exe, Prefix: f.srv.URL + "/dl/", HTTP: f.srv.Client()}, exe
}

func TestCheckAndApply(t *testing.T) {
	f := newFake(t, "v0.4.0", "copy-count_0.4.0_linux_amd64.tar.gz", tarGz(t, "copy-count", []byte("NUEVO")))
	c, exe := f.checker(t, "0.3.0", "linux")
	info := c.Check(context.Background(), false)
	if !info.Available || info.Latest != "0.4.0" || !info.CanApply || info.Notes != "notas" || info.Error != "" {
		t.Fatalf("info: %+v", info)
	}
	// segunda consulta: usa la caché
	c.Check(context.Background(), false)
	if f.apiCalls != 1 {
		t.Errorf("la caché no funcionó: %d llamadas", f.apiCalls)
	}
	c.Check(context.Background(), true)
	if f.apiCalls != 2 {
		t.Errorf("force debe consultar de nuevo: %d", f.apiCalls)
	}
	ver, err := c.Apply(context.Background())
	if err != nil || ver != "0.4.0" {
		t.Fatalf("Apply: %q %v", ver, err)
	}
	b, _ := os.ReadFile(exe)
	if string(b) != "NUEVO" {
		t.Errorf("ejecutable = %q", b)
	}
	if st, _ := os.Stat(exe); st.Mode()&0o111 == 0 {
		t.Error("el ejecutable nuevo no es ejecutable")
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".cc-*"))
	extra, _ := os.ReadDir(filepath.Dir(exe))
	if len(left) != 0 || len(extra) != 1 {
		t.Errorf("quedaron archivos temporales: %v", extra)
	}
}

func TestApplyWindowsZip(t *testing.T) {
	f := newFake(t, "v0.4.0", "copy-count_0.4.0_windows_amd64.zip", zipOf(t, "copy-count.exe", []byte("EXE")))
	c, exe := f.checker(t, "0.3.0", "windows")
	if _, err := c.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "EXE" {
		t.Errorf("ejecutable = %q", b)
	}
}

func TestApplyTrayPicksTrayArchive(t *testing.T) {
	f := newFake(t, "v0.4.0", "copy-count-tray_0.4.0_linux_amd64.tar.gz", tarGz(t, "copy-count-tray", []byte("TRAY")))
	c, exe := f.checker(t, "0.3.0", "linux")
	tray := filepath.Join(filepath.Dir(exe), "copy-count-tray")
	os.Rename(exe, tray)
	c.Exe = tray
	if _, err := c.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(tray); string(b) != "TRAY" {
		t.Errorf("ejecutable = %q", b)
	}
}

func TestApplyRejects(t *testing.T) {
	asset := "copy-count_0.4.0_linux_amd64.tar.gz"
	t.Run("suma incorrecta", func(t *testing.T) {
		f := newFake(t, "v0.4.0", asset, tarGz(t, "copy-count", []byte("NUEVO")))
		f.badSum = true
		c, exe := f.checker(t, "0.3.0", "linux")
		if _, err := c.Apply(context.Background()); err == nil || !strings.Contains(err.Error(), "suma") {
			t.Fatalf("err=%v", err)
		}
		if b, _ := os.ReadFile(exe); string(b) != "viejo" {
			t.Error("no debe tocar el ejecutable")
		}
	})
	t.Run("sin checksums", func(t *testing.T) {
		f := newFake(t, "v0.4.0", asset, tarGz(t, "copy-count", []byte("NUEVO")))
		f.noSums = true
		c, _ := f.checker(t, "0.3.0", "linux")
		if _, err := c.Apply(context.Background()); err == nil {
			t.Fatal("debe fallar")
		}
	})
	t.Run("descarga de otro dominio", func(t *testing.T) {
		f := newFake(t, "v0.4.0", asset, tarGz(t, "copy-count", []byte("NUEVO")))
		f.foreign = true
		c, _ := f.checker(t, "0.3.0", "linux")
		if _, err := c.Apply(context.Background()); err == nil || !strings.Contains(err.Error(), "confiable") {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("archivo sin el programa", func(t *testing.T) {
		f := newFake(t, "v0.4.0", asset, tarGz(t, "otra-cosa", []byte("X")))
		c, exe := f.checker(t, "0.3.0", "linux")
		if _, err := c.Apply(context.Background()); err == nil {
			t.Fatal("debe fallar")
		}
		if b, _ := os.ReadFile(exe); string(b) != "viejo" {
			t.Error("no debe tocar el ejecutable")
		}
	})
	t.Run("ya al día", func(t *testing.T) {
		f := newFake(t, "v0.3.0", "copy-count_0.3.0_linux_amd64.tar.gz", tarGz(t, "copy-count", []byte("X")))
		c, _ := f.checker(t, "0.3.0", "linux")
		if info := c.Check(context.Background(), false); info.Available {
			t.Errorf("no debería haber novedad: %+v", info)
		}
		if _, err := c.Apply(context.Background()); err == nil {
			t.Fatal("debe fallar")
		}
	})
	t.Run("plataforma sin archivo", func(t *testing.T) {
		f := newFake(t, "v0.4.0", asset, tarGz(t, "copy-count", []byte("X")))
		c, _ := f.checker(t, "0.3.0", "linux")
		c.GOARCH = "riscv64"
		info := c.Check(context.Background(), false)
		if !info.Available || info.CanApply || info.Reason == "" {
			t.Errorf("info: %+v", info)
		}
	})
	t.Run("versión de desarrollo", func(t *testing.T) {
		f := newFake(t, "v0.4.0", asset, tarGz(t, "copy-count", []byte("X")))
		c, _ := f.checker(t, "dev", "linux")
		if info := c.Check(context.Background(), false); info.Available || f.apiCalls != 0 {
			t.Errorf("dev no consulta: %+v calls=%d", info, f.apiCalls)
		}
		if _, err := c.Apply(context.Background()); err == nil {
			t.Fatal("debe fallar")
		}
	})
}

func TestCheckOffline(t *testing.T) {
	c := &Checker{Version: "0.3.0", API: "http://127.0.0.1:1", HTTP: &http.Client{Timeout: time.Second}}
	info := c.Check(context.Background(), false)
	if info.Error == "" || info.Available {
		t.Errorf("info: %+v", info)
	}
}
