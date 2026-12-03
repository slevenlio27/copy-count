// Package update comprueba si hay una versión nueva de Copy Count en GitHub
// Releases y, si el usuario lo confirma, descarga el archivo de su plataforma,
// verifica su suma SHA-256 y reemplaza el ejecutable. Solo usa la biblioteca estándar.
package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultRepo   = "slevenlio27/copy-count"
	defaultAPI    = "https://api.github.com"
	cacheTTL      = 6 * time.Hour
	maxBinary     = 200 << 20 // tope del binario extraído
	maxDownload   = 200 << 20 // tope del archivo descargado
	maxNotesBytes = 2000
)

// Info es el resultado de una comprobación, listo para enviarse al panel.
type Info struct {
	Enabled   bool   `json:"enabled"`
	Current   string `json:"current"`
	Latest    string `json:"latest,omitempty"`
	Available bool   `json:"available"`
	URL       string `json:"url,omitempty"`   // página del release
	Notes     string `json:"notes,omitempty"` // notas del release (texto)
	CanApply  bool   `json:"canApply"`        // se puede actualizar desde el panel
	Reason    string `json:"reason,omitempty"`
	CheckedAt int64  `json:"checkedAt,omitempty"`
	Error     string `json:"error,omitempty"`
}

type asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type release struct {
	Tag    string  `json:"tag_name"`
	URL    string  `json:"html_url"`
	Body   string  `json:"body"`
	Assets []asset `json:"assets"`
}

// Checker consulta GitHub (con caché) y aplica actualizaciones.
type Checker struct {
	Version string       // versión en ejecución (p. ej. "0.3.0" o "dev")
	Repo    string       // "dueño/repositorio"
	API     string       // base de la API (cambia en las pruebas)
	HTTP    *http.Client // cliente HTTP
	GOOS    string
	GOARCH  string
	Exe     string // ejecutable a reemplazar; vacío: el actual
	Prefix  string // las descargas deben empezar así (por defecto, los releases del repositorio)
	Now     func() time.Time

	mu      sync.Mutex
	cached  release
	cachedT time.Time
	cacheOK bool
	applyMu sync.Mutex
}

// New crea un Checker para la versión dada.
func New(version string) *Checker {
	return &Checker{Version: version}
}

func (c *Checker) repo() string {
	if c.Repo != "" {
		return c.Repo
	}
	return DefaultRepo
}
func (c *Checker) api() string {
	if c.API != "" {
		return strings.TrimRight(c.API, "/")
	}
	return defaultAPI
}
func (c *Checker) prefix() string {
	if c.Prefix != "" {
		return c.Prefix
	}
	return "https://github.com/" + c.repo() + "/releases/download/"
}
func (c *Checker) goos() string {
	if c.GOOS != "" {
		return c.GOOS
	}
	return runtime.GOOS
}
func (c *Checker) goarch() string {
	if c.GOARCH != "" {
		return c.GOARCH
	}
	return runtime.GOARCH
}
func (c *Checker) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}
func (c *Checker) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

// Current devuelve la versión en ejecución sin el prefijo "v".
func (c *Checker) Current() string { return strings.TrimPrefix(c.Version, "v") }

// Releasable dice si esta compilación es una versión publicada (no "dev").
func (c *Checker) Releasable() bool {
	_, ok := parseVersion(c.Current())
	return ok
}

// Check devuelve la información de la última versión. Con force=false usa un
// resultado en caché de hasta 6 horas.
func (c *Checker) Check(ctx context.Context, force bool) Info {
	info := Info{Enabled: true, Current: c.Current()}
	if !c.Releasable() {
		info.Reason = "dev"
		return info
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if force || !c.cacheOK || c.now().Sub(c.cachedT) > cacheTTL {
		rel, err := c.fetchLatest(ctx)
		if err != nil {
			info.Error = err.Error()
			if !c.cacheOK {
				return info
			}
			// sin red: se muestra lo último que se supo
		} else {
			c.cached, c.cachedT, c.cacheOK = rel, c.now(), true
		}
	}
	rel := c.cached
	info.CheckedAt = c.cachedT.Unix()
	info.Latest = strings.TrimPrefix(rel.Tag, "v")
	info.URL = rel.URL
	info.Notes = rel.Body
	if len(info.Notes) > maxNotesBytes {
		info.Notes = info.Notes[:maxNotesBytes] + "…"
	}
	info.Available = newer(info.Latest, info.Current)
	if info.Available {
		if _, err := c.plan(rel); err != nil {
			info.Reason = err.Error()
		} else {
			info.CanApply = true
		}
	}
	return info
}

func (c *Checker) fetchLatest(ctx context.Context) (release, error) {
	var rel release
	req, err := http.NewRequestWithContext(ctx, "GET", c.api()+"/repos/"+c.repo()+"/releases/latest", nil)
	if err != nil {
		return rel, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "copy-count-updater")
	cl := *c.client()
	cl.Timeout = 15 * time.Second
	resp, err := cl.Do(req)
	if err != nil {
		return rel, errors.New("no se pudo consultar GitHub")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return rel, fmt.Errorf("GitHub respondió %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return rel, errors.New("respuesta de GitHub inválida")
	}
	if _, ok := parseVersion(strings.TrimPrefix(rel.Tag, "v")); !ok {
		return release{}, errors.New("versión de GitHub inválida")
	}
	return rel, nil
}

// exePath devuelve el ejecutable que se reemplazaría.
func (c *Checker) exePath() (string, error) {
	if c.Exe != "" {
		return c.Exe, nil
	}
	return ExePath()
}

type plan struct {
	archive, checksums asset
	binary             string // nombre del binario dentro del archivo
	exe                string
	version            string
}

// plan decide qué archivo descargar y comprueba que se pueda escribir el ejecutable.
func (c *Checker) plan(rel release) (plan, error) {
	var p plan
	p.version = strings.TrimPrefix(rel.Tag, "v")
	exe, err := c.exePath()
	if err != nil {
		return p, errors.New("no se encontró el ejecutable")
	}
	p.exe = exe
	base := strings.TrimSuffix(filepath.Base(exe), ".exe")
	name := "copy-count"
	if strings.HasPrefix(base, "copy-count-tray") {
		name = "copy-count-tray"
	}
	p.binary = name
	ext := ".tar.gz"
	if c.goos() == "windows" {
		ext = ".zip"
		p.binary += ".exe"
	}
	want := fmt.Sprintf("%s_%s_%s_%s%s", name, p.version, c.goos(), c.goarch(), ext)
	for _, a := range rel.Assets {
		switch a.Name {
		case want:
			p.archive = a
		case "checksums.txt":
			p.checksums = a
		}
	}
	if p.archive.URL == "" {
		return p, errors.New("el release no incluye un archivo para esta plataforma")
	}
	if p.checksums.URL == "" {
		return p, errors.New("el release no incluye checksums.txt")
	}
	for _, a := range []asset{p.archive, p.checksums} {
		if !strings.HasPrefix(a.URL, c.prefix()) {
			return p, errors.New("el release apunta a una descarga no confiable")
		}
	}
	if err := canWrite(filepath.Dir(exe)); err != nil {
		return p, errors.New("sin permiso para reemplazar el programa (instálalo de nuevo a mano)")
	}
	return p, nil
}

func canWrite(dir string) error {
	f, err := os.CreateTemp(dir, ".cc-write-test-")
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(f.Name())
}

// Apply descarga la última versión, la verifica y reemplaza el ejecutable.
// Devuelve la versión instalada. El llamador debe reiniciar el programa.
func (c *Checker) Apply(ctx context.Context) (string, error) {
	if !c.applyMu.TryLock() {
		return "", errors.New("ya hay una actualización en curso")
	}
	defer c.applyMu.Unlock()
	if !c.Releasable() {
		return "", errors.New("esta compilación de desarrollo no se actualiza sola")
	}
	rel, err := c.fetchLatest(ctx)
	if err != nil {
		return "", err
	}
	if !newer(strings.TrimPrefix(rel.Tag, "v"), c.Current()) {
		return "", errors.New("ya tienes la última versión")
	}
	p, err := c.plan(rel)
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(filepath.Dir(p.exe), ".cc-update-")
	if err != nil {
		return "", errors.New("sin permiso para reemplazar el programa (instálalo de nuevo a mano)")
	}
	defer os.RemoveAll(dir)

	sums, err := c.download(ctx, p.checksums.URL, filepath.Join(dir, "checksums.txt"), 1<<20)
	if err != nil {
		return "", err
	}
	want, err := findSum(sums, p.archive.Name)
	if err != nil {
		return "", err
	}
	arch := filepath.Join(dir, "archive")
	if _, err := c.download(ctx, p.archive.URL, arch, maxDownload); err != nil {
		return "", err
	}
	got, err := fileSum(arch)
	if err != nil {
		return "", err
	}
	if got != want {
		return "", errors.New("la suma de verificación no coincide; no se instaló nada")
	}
	newBin := filepath.Join(dir, "new-binary")
	if strings.HasSuffix(p.archive.Name, ".zip") {
		err = extractZip(arch, p.binary, newBin)
	} else {
		err = extractTarGz(arch, p.binary, newBin)
	}
	if err != nil {
		return "", err
	}
	if err := replaceExe(p.exe, newBin); err != nil {
		return "", fmt.Errorf("no se pudo reemplazar el programa: %v", err)
	}
	return p.version, nil
}

// download guarda url en dest (máximo max bytes) y devuelve su contenido si es texto pequeño.
func (c *Checker) download(ctx context.Context, url, dest string, max int64) (string, error) {
	if !strings.HasPrefix(url, c.prefix()) {
		return "", errors.New("descarga no confiable")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "copy-count-updater")
	resp, err := c.client().Do(req)
	if err != nil {
		return "", errors.New("falló la descarga")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("la descarga respondió %d", resp.StatusCode)
	}
	f, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, max+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", errors.New("falló la descarga")
	}
	if n > max {
		return "", errors.New("el archivo descargado es demasiado grande")
	}
	if max <= 1<<20 {
		b, _ := os.ReadFile(dest)
		return string(b), nil
	}
	return "", nil
}

func findSum(checksums, name string) (string, error) {
	for _, ln := range strings.Split(checksums, "\n") {
		f := strings.Fields(ln)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", errors.New("checksums.txt no incluye el archivo")
}

func fileSum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeLimited(dst string, r io.Reader) error {
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(r, maxBinary+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > maxBinary {
		return errors.New("el programa extraído es demasiado grande")
	}
	if n == 0 {
		return errors.New("el programa extraído está vacío")
	}
	return nil
}

func extractTarGz(archive, name, dst string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return errors.New("archivo dañado")
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return errors.New("el archivo no contiene el programa")
		}
		if err != nil {
			return errors.New("archivo dañado")
		}
		if h.Typeflag == tar.TypeReg && filepath.Base(h.Name) == name {
			return writeLimited(dst, tr)
		}
	}
}

func extractZip(archive, name, dst string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return errors.New("archivo dañado")
	}
	defer zr.Close()
	for _, zf := range zr.File {
		if !zf.FileInfo().IsDir() && filepath.Base(zf.Name) == name {
			rc, err := zf.Open()
			if err != nil {
				return errors.New("archivo dañado")
			}
			defer rc.Close()
			return writeLimited(dst, rc)
		}
	}
	return errors.New("el archivo no contiene el programa")
}

// replaceExe pone newBin en lugar de exe. En Windows un programa en uso no se
// puede borrar pero sí renombrar: el anterior queda como .old y se borra al arrancar.
func replaceExe(exe, newBin string) error {
	staged := exe + ".new"
	in, err := os.Open(newBin)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := writeLimited(staged, in); err != nil {
		os.Remove(staged)
		return err
	}
	if runtime.GOOS == "windows" {
		old := exe + ".old"
		os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			os.Remove(staged)
			return err
		}
		if err := os.Rename(staged, exe); err != nil {
			os.Rename(old, exe) // deshace
			os.Remove(staged)
			return err
		}
		return nil
	}
	if err := os.Rename(staged, exe); err != nil {
		os.Remove(staged)
		return err
	}
	return nil
}

var (
	exeOnce sync.Once
	exeVal  string
	exeErr  error
)

func init() { ExePath() } // se fija al arrancar: tras reemplazar el archivo Linux lo marca "(deleted)"

// ExePath es la ruta del ejecutable en marcha.
func ExePath() (string, error) {
	exeOnce.Do(func() {
		p, err := os.Executable()
		if err != nil {
			exeErr = err
			return
		}
		p = strings.TrimSuffix(p, " (deleted)")
		if r, err := filepath.EvalSymlinks(p); err == nil {
			p = r
		}
		exeVal = p
	})
	return exeVal, exeErr
}

// CleanupOld borra restos de una actualización anterior (Windows).
func CleanupOld() {
	if p, err := ExePath(); err == nil {
		os.Remove(p + ".old")
		os.Remove(p + ".new")
	}
}

// ---- versiones ----

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// newer dice si latest es estrictamente posterior a current.
func newer(latest, current string) bool {
	a, ok1 := parseVersion(latest)
	b, ok2 := parseVersion(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}
