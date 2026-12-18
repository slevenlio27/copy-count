// Package web sirve el panel en el navegador y su API JSON.
package web

import (
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/slevenlio27/copy-count/internal/alerts"
	"github.com/slevenlio27/copy-count/internal/auth"
	"github.com/slevenlio27/copy-count/internal/discover"
	"github.com/slevenlio27/copy-count/internal/export"
	"github.com/slevenlio27/copy-count/internal/notify"
	"github.com/slevenlio27/copy-count/internal/poller"
	"github.com/slevenlio27/copy-count/internal/printlog"
	"github.com/slevenlio27/copy-count/internal/profiles"
	"github.com/slevenlio27/copy-count/internal/push"
	"github.com/slevenlio27/copy-count/internal/snmpclient"
	"github.com/slevenlio27/copy-count/internal/store"
	"github.com/slevenlio27/copy-count/internal/summary"
)

//go:embed static
var staticFS embed.FS

// Discoverer busca impresoras en la red (la implementa discover.Scanner).
type Discoverer interface {
	Start(community, cidr string) error
	Status() discover.Status
}

type Server struct {
	St   *store.Store
	Now  func() time.Time
	Disc Discoverer    // nil: se crea el buscador estándar
	Send notify.Sender // nil: SMTP real
	// TelegramAPI cambia la dirección de la API de Telegram (pruebas); vacío: la real.
	TelegramAPI string
	// Auth activa el control de acceso (usuarios, sesiones, validación de Host y
	// Origin). Si es false el panel queda abierto (pruebas).
	Auth bool
	// Loopback: el panel solo escucha en este equipo. Permite trabajar sin
	// contraseña (si se elige) y activa la defensa contra DNS rebinding.
	Loopback bool
	// Updater comprueba y aplica actualizaciones; nil las desactiva (pruebas).
	Updater Updater
	// Restart reinicia el programa tras aplicar una actualización.
	Restart func()
	// DBPath es el archivo de la base de datos; permite dejar restauraciones pendientes.
	DBPath string

	limOnce sync.Once
	limiter *auth.Limiter
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	if s.Disc == nil {
		s.Disc = discover.New()
	}
	sub, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /", pwaHeaders(http.FileServer(http.FS(sub))))
	mux.HandleFunc("GET /api/session", s.session)
	mux.HandleFunc("POST /api/setup", s.setup)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("GET /api/users", s.listUsers)
	mux.HandleFunc("POST /api/users", s.addUser)
	mux.HandleFunc("DELETE /api/users/{id}", s.deleteUser)
	mux.HandleFunc("PUT /api/users/{id}/password", s.resetPassword)
	mux.HandleFunc("PUT /api/me/password", s.changeMyPassword)
	mux.HandleFunc("GET /api/printers", s.listPrinters)
	mux.HandleFunc("POST /api/printers", s.addPrinter)
	mux.HandleFunc("DELETE /api/printers/{id}", s.deletePrinter)
	mux.HandleFunc("POST /api/printers/{id}/poll", s.pollPrinter)
	mux.HandleFunc("POST /api/printers/{id}/readings", s.manualReading)
	mux.HandleFunc("GET /api/profiles", s.listProfiles)
	mux.HandleFunc("POST /api/profiles/suggest", s.suggestProfile)
	mux.HandleFunc("POST /api/detect", s.detect)
	mux.HandleFunc("POST /api/discover", s.startDiscover)
	mux.HandleFunc("GET /api/discover", s.discoverStatus)
	mux.HandleFunc("GET /api/summary", s.summary)
	mux.HandleFunc("GET /api/settings", s.getSettings)
	mux.HandleFunc("PUT /api/settings", s.putSettings)
	mux.HandleFunc("PUT /api/printers/{id}/costs", s.putPrinterCosts)
	mux.HandleFunc("POST /api/jobs/import", s.importJobs)
	mux.HandleFunc("GET /api/jobs/report", s.jobReport)
	mux.HandleFunc("GET /api/jobs/report.xlsx", s.jobReportXLSX)
	mux.HandleFunc("GET /api/jobs/users", s.jobUsers)
	mux.HandleFunc("PUT /api/jobs/users", s.putJobUser)
	mux.HandleFunc("GET /api/supplies", s.supplies)
	mux.HandleFunc("GET /api/alerts", s.alerts)
	mux.HandleFunc("GET /api/alert-rules", s.listRules)
	mux.HandleFunc("POST /api/alert-rules", s.addRule)
	mux.HandleFunc("DELETE /api/alert-rules/{id}", s.deleteRule)
	mux.HandleFunc("GET /api/quotas", s.listQuotas)
	mux.HandleFunc("POST /api/quotas", s.addQuota)
	mux.HandleFunc("DELETE /api/quotas/{id}", s.deleteQuota)
	mux.HandleFunc("GET /api/notifications", s.getNotify)
	mux.HandleFunc("PUT /api/notifications", s.putNotify)
	mux.HandleFunc("POST /api/notifications/send-now", s.sendNow)
	mux.HandleFunc("GET /api/push", s.getPush)
	mux.HandleFunc("PUT /api/push", s.putPush)
	mux.HandleFunc("POST /api/push/test", s.testPush)
	mux.HandleFunc("GET /api/backup", s.downloadBackup)
	mux.HandleFunc("POST /api/restore", s.uploadRestore)
	mux.HandleFunc("DELETE /api/restore", s.cancelRestore)
	mux.HandleFunc("GET /api/update", s.getUpdate)
	mux.HandleFunc("PUT /api/update", s.putUpdate)
	mux.HandleFunc("POST /api/update/apply", s.applyUpdate)
	mux.HandleFunc("GET /api/stats", s.stats)
	mux.HandleFunc("GET /api/trends", s.trends)
	mux.HandleFunc("GET /api/export.xlsx", s.exportXLSX)
	mux.HandleFunc("GET /api/business", s.getBusiness)
	mux.HandleFunc("PUT /api/business", s.putBusiness)
	mux.HandleFunc("GET /api/clients", s.listClients)
	mux.HandleFunc("POST /api/clients", s.addClient)
	mux.HandleFunc("PUT /api/clients/{id}", s.putClient)
	mux.HandleFunc("DELETE /api/clients/{id}", s.deleteClient)
	mux.HandleFunc("GET /api/clients/{id}/receipt.pdf", s.clientReceipt)
	if !s.Auth {
		return jsonOnly(mux)
	}
	return s.guard(jsonOnly(mux))
}

// pwaHeaders da a los archivos de la app instalable (PWA) los tipos y cabeceras
// correctos sin depender del sistema: el manifiesto con su tipo MIME y el service
// worker siempre revalidado, para que las actualizaciones lleguen.
func pwaHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manifest.webmanifest":
			w.Header().Set("Content-Type", "application/manifest+json")
		case "/sw.js":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Service-Worker-Allowed", "/")
		}
		next.ServeHTTP(w, r)
	})
}

// jsonOnly rechaza escrituras que no sean JSON: evita que otra página web
// abierta en el navegador envíe formularios a este servidor local.
func jsonOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost || r.Method == http.MethodDelete || r.Method == http.MethodPut {
			if r.Header.Get("Content-Type") != "application/json" && r.Header.Get("X-Requested-With") != "copy-count" {
				fail(w, 415, "se esperaba application/json")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func ok(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (s *Server) listPrinters(w http.ResponseWriter, r *http.Request) {
	ps, err := s.St.Printers()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, ps)
}

func (s *Server) addPrinter(w http.ResponseWriter, r *http.Request) {
	var p store.Printer
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&p); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	if p.Profile == "" {
		p.Profile = "auto" // detectar la marca al leer por primera vez
	}
	id, err := s.St.AddPrinter(p)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	p, _ = s.St.Printer(id)
	// En modo SNMP intenta una primera lectura para validar la configuración.
	if p.Mode == "snmp" {
		if err := poller.PollOne(s.St, p); err != nil {
			p, _ = s.St.Printer(id)
		}
		p, _ = s.St.Printer(id)
	}
	ok(w, p)
}

func (s *Server) listProfiles(w http.ResponseWriter, r *http.Request) {
	ok(w, profiles.All())
}

// suggestProfile genera un perfil de impresora a partir de un snmpwalk pegado o subido.
func (s *Server) suggestProfile(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Walk  string
		Color *int64
		Mono  *int64
		ID    string
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido o volcado demasiado grande (máximo 8 MB)")
		return
	}
	entries, err := profiles.ParseWalk(strings.NewReader(in.Walk))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	h := profiles.ParseHints(in.Walk)
	if in.Color != nil {
		h.Color = in.Color
	}
	if in.Mono != nil {
		h.Mono = in.Mono
	}
	if in.ID != "" {
		h.ID = in.ID
	}
	sg, err := profiles.Suggest(entries, h)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ok(w, map[string]any{"json": sg.JSON(), "profile": sg.Profile, "model": sg.Model, "total": sg.Total, "candidates": sg.Candidates, "warnings": sg.Warnings})
}

// detect identifica marca y modelo de una impresora por IP sin guardarla.
func (s *Server) detect(w http.ResponseWriter, r *http.Request) {
	var in struct{ Host, Community string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil || in.Host == "" {
		fail(w, 400, "indica la dirección de la impresora")
		return
	}
	if in.Community == "" {
		in.Community = "public"
	}
	d, err := snmpclient.Detect(in.Host, in.Community, 0)
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	ok(w, map[string]any{"profile": d.Profile, "recognized": d.Recognized, "sysObjectId": d.SysObjectID, "descr": d.Descr, "model": d.Model})
}

func (s *Server) startDiscover(w http.ResponseWriter, r *http.Request) {
	var in struct{ Community, CIDR string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil && r.ContentLength != 0 {
		fail(w, 400, "JSON inválido")
		return
	}
	switch err := s.Disc.Start(in.Community, in.CIDR); err {
	case nil:
		w.WriteHeader(http.StatusAccepted)
		s.discoverStatus(w, r)
	case discover.ErrBusy:
		fail(w, 409, err.Error())
	case discover.ErrCooldown:
		w.Header().Set("Retry-After", "10")
		fail(w, 429, err.Error())
	default:
		fail(w, 400, err.Error())
	}
}

// discoverStatus devuelve el avance y marca las impresoras que ya están registradas.
func (s *Server) discoverStatus(w http.ResponseWriter, r *http.Request) {
	st := s.Disc.Status()
	have := map[string]bool{}
	if ps, err := s.St.Printers(); err == nil {
		for _, p := range ps {
			h := p.Host
			if hh, _, err := net.SplitHostPort(h); err == nil {
				h = hh
			}
			have[h] = true
		}
	}
	for i := range st.Devices {
		st.Devices[i].Added = have[st.Devices[i].Host]
	}
	ok(w, st)
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func (s *Server) deletePrinter(w http.ResponseWriter, r *http.Request) {
	id, good := pathID(r)
	if !good {
		fail(w, 400, "id inválido")
		return
	}
	if err := s.St.DeletePrinter(id); err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, map[string]bool{"ok": true})
}

func (s *Server) pollPrinter(w http.ResponseWriter, r *http.Request) {
	id, good := pathID(r)
	if !good {
		fail(w, 400, "id inválido")
		return
	}
	p, err := s.St.Printer(id)
	if err != nil {
		fail(w, 404, "impresora no encontrada")
		return
	}
	if p.Mode != "snmp" {
		fail(w, 400, "esta impresora es de captura manual")
		return
	}
	if err := poller.PollOne(s.St, p); err != nil {
		fail(w, 502, err.Error())
		return
	}
	p, _ = s.St.Printer(id)
	ok(w, p)
}

func (s *Server) manualReading(w http.ResponseWriter, r *http.Request) {
	id, good := pathID(r)
	if !good {
		fail(w, 400, "id inválido")
		return
	}
	if _, err := s.St.Printer(id); err != nil {
		fail(w, 404, "impresora no encontrada")
		return
	}
	var in struct {
		Total, Color, Mono *int64
		TS                 int64 // opcional, unix segundos
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	for _, v := range []*int64{in.Total, in.Color, in.Mono} {
		if v != nil && *v < 0 {
			fail(w, 400, "los contadores no pueden ser negativos")
			return
		}
	}
	rd := store.Reading{PrinterID: id, TS: in.TS, Total: in.Total, Color: in.Color, Mono: in.Mono, Source: "manual"}
	if err := s.St.AddReading(rd); err != nil {
		fail(w, 400, err.Error())
		return
	}
	p, _ := s.St.Printer(id)
	ok(w, p)
}

func (s *Server) parseRange(r *http.Request) (from, to time.Time, err error) {
	loc := s.now().Location()
	today := s.now()
	parse := func(k string, def time.Time) (time.Time, error) {
		v := r.URL.Query().Get(k)
		if v == "" {
			return def, nil
		}
		return time.ParseInLocation("2006-01-02", v, loc)
	}
	if from, err = parse("from", today); err != nil {
		return
	}
	if to, err = parse("to", from); err != nil {
		return
	}
	if to.Before(from) {
		err = fmt.Errorf("la fecha final es anterior a la inicial")
	} else if to.Sub(from) > 366*24*time.Hour {
		err = fmt.Errorf("el rango máximo es de un año")
	}
	return
}

func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	from, to, err := s.parseRange(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	rows, err := s.rowsWithCosts(from, to)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	if rows == nil {
		rows = []summary.Row{}
	}
	ok(w, rows)
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	set, err := s.St.Settings()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, set)
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var in store.Settings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	if err := s.St.SetSettings(in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.getSettings(w, r)
}

// putPrinterCosts fija el precio propio de una impresora; null borra el precio y vuelve al global.
func (s *Server) putPrinterCosts(w http.ResponseWriter, r *http.Request) {
	id, good := pathID(r)
	if !good {
		fail(w, 400, "id inválido")
		return
	}
	var in struct{ CostColor, CostMono *float64 }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	switch err := s.St.SetPrinterCosts(id, in.CostColor, in.CostMono); {
	case errors.Is(err, sql.ErrNoRows):
		fail(w, 404, "impresora no encontrada")
		return
	case err != nil:
		fail(w, 400, err.Error())
		return
	}
	p, _ := s.St.Printer(id)
	ok(w, p)
}

// importJobs importa un registro de impresión pegado o subido desde el panel.
func (s *Server) importJobs(w http.ResponseWriter, r *http.Request) {
	var in struct{ Format, Data string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido o archivo demasiado grande (máximo 16 MB)")
		return
	}
	var res printlog.Result
	var err error
	switch in.Format {
	case "cups":
		res, err = printlog.ParseCUPS(strings.NewReader(in.Data))
	case "csv":
		res, err = printlog.ParseCSV(strings.NewReader(in.Data), s.now().Location())
	default:
		fail(w, 400, "formato inválido (cups o csv)")
		return
	}
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	n, err := s.St.AddPrintJobs(toStoreJobs(res.Jobs))
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, map[string]int{"read": len(res.Jobs), "imported": n, "duplicates": len(res.Jobs) - n, "skipped": res.Skipped})
}

func toStoreJobs(js []printlog.Job) []store.PrintJob {
	out := make([]store.PrintJob, len(js))
	for i, j := range js {
		out[i] = store.PrintJob{TS: j.TS, User: j.User, Printer: j.Printer, Pages: j.Pages, Doc: j.Doc, Ref: j.Ref, Source: j.Source}
	}
	return out
}

type jobReportRow struct {
	store.JobUsage
	Cost float64 `json:"cost"` // estimado al precio de blanco y negro
}

func (s *Server) jobRows(r *http.Request) ([]jobReportRow, string, error) {
	from, to, err := s.parseRange(r)
	if err != nil {
		return nil, "", err
	}
	by := r.URL.Query().Get("by")
	if by == "" {
		by = "user"
	}
	us, err := s.St.JobReport(from.Unix(), to.AddDate(0, 0, 1).Unix(), by)
	if err != nil {
		return nil, "", err
	}
	set, _ := s.St.Settings()
	out := make([]jobReportRow, len(us))
	for i, u := range us {
		out[i] = jobReportRow{u, summary.Money(float64(u.Pages) * set.CostMono)}
	}
	return out, by, nil
}

func (s *Server) jobReport(w http.ResponseWriter, r *http.Request) {
	rows, _, err := s.jobRows(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ok(w, rows)
}

func (s *Server) jobReportXLSX(w http.ResponseWriter, r *http.Request) {
	rows, by, err := s.jobRows(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	er := make([]export.JobRow, len(rows))
	for i, x := range rows {
		er[i] = export.JobRow{Key: x.Key, Jobs: x.Jobs, Pages: x.Pages, Cost: x.Cost}
	}
	set, _ := s.St.Settings()
	data, err := export.JobsExcel(map[string]string{"user": "Usuario", "department": "Departamento", "printer": "Impresora"}[by], er, set.Currency)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="copy-count_reporte_`+by+`.xlsx"`)
	w.Write(data)
}

func (s *Server) jobUsers(w http.ResponseWriter, r *http.Request) {
	us, err := s.St.JobUsers()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, us)
}

func (s *Server) putJobUser(w http.ResponseWriter, r *http.Request) {
	var in store.UserDept
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	if err := s.St.SetUserDept(in.User, in.Dept); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.jobUsers(w, r)
}

func (s *Server) supplies(w http.ResponseWriter, r *http.Request) {
	list, err := s.St.Supplies()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, list)
}

func (s *Server) alerts(w http.ResponseWriter, r *http.Request) {
	as, err := alerts.Evaluate(s.St, s.now())
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, as)
}

func (s *Server) listRules(w http.ResponseWriter, r *http.Request) {
	rs, err := s.St.AlertRules()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, rs)
}

func (s *Server) addRule(w http.ResponseWriter, r *http.Request) {
	var in store.AlertRule
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	if _, err := s.St.AddAlertRule(in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.listRules(w, r)
}

func (s *Server) deleteRule(w http.ResponseWriter, r *http.Request) {
	id, good := pathID(r)
	if !good {
		fail(w, 400, "id inválido")
		return
	}
	if err := s.St.DeleteAlertRule(id); err != nil {
		fail(w, 500, err.Error())
		return
	}
	s.listRules(w, r)
}

func (s *Server) listQuotas(w http.ResponseWriter, r *http.Request) {
	us, err := alerts.QuotaUsage(s.St, s.now())
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, us)
}

func (s *Server) addQuota(w http.ResponseWriter, r *http.Request) {
	var in store.Quota
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	if _, err := s.St.AddQuota(in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.listQuotas(w, r)
}

func (s *Server) deleteQuota(w http.ResponseWriter, r *http.Request) {
	id, good := pathID(r)
	if !good {
		fail(w, 400, "id inválido")
		return
	}
	if err := s.St.DeleteQuota(id); err != nil {
		fail(w, 500, err.Error())
		return
	}
	s.listQuotas(w, r)
}

// notifyView es la configuración sin la contraseña (solo se informa si existe).
type notifyView struct {
	notify.Config
	PasswordSet bool `json:"passwordSet"`
}

func (s *Server) getNotify(w http.ResponseWriter, r *http.Request) {
	c, err := notify.Load(s.St)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	v := notifyView{Config: c, PasswordSet: c.Password != ""}
	v.Password = ""
	ok(w, v)
}

func (s *Server) putNotify(w http.ResponseWriter, r *http.Request) {
	old, err := notify.Load(s.St)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	var in struct {
		notify.Config
		ClearPassword bool `json:"clearPassword"`
	}
	in.Config = old
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	c := in.Config
	switch {
	case in.ClearPassword:
		c.Password = ""
	case c.Password == "":
		c.Password = old.Password // vacío = conservar la contraseña guardada
	}
	// El estado interno no lo controla el cliente.
	c.LastEmail, c.LastExport, c.LastResult = old.LastEmail, old.LastExport, old.LastResult
	if err := notify.Save(s.St, c); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.getNotify(w, r)
}

// pushView es la configuración de avisos sin los secretos (solo se informa si existen).
type pushView struct {
	push.Config
	TelegramTokenSet bool `json:"telegramTokenSet"`
	WebhookSecretSet bool `json:"webhookSecretSet"`
}

func (s *Server) getPush(w http.ResponseWriter, r *http.Request) {
	c, err := push.Load(s.St)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	v := pushView{Config: c, TelegramTokenSet: c.TelegramToken != "", WebhookSecretSet: c.WebhookSecret != ""}
	v.TelegramToken, v.WebhookSecret = "", ""
	ok(w, v)
}

// mergePush completa con lo guardado los secretos que el cliente deja vacíos.
func mergePush(in, old push.Config) push.Config {
	if in.TelegramToken == "" {
		in.TelegramToken = old.TelegramToken
	}
	if in.WebhookSecret == "" {
		in.WebhookSecret = old.WebhookSecret
	}
	return in
}

func (s *Server) readPush(w http.ResponseWriter, r *http.Request, v any) (push.Config, bool) {
	old, err := push.Load(s.St)
	if err != nil {
		fail(w, 500, err.Error())
		return old, false
	}
	var in struct {
		push.Config
		ClearToken  bool   `json:"clearToken"`
		ClearSecret bool   `json:"clearSecret"`
		Channel     string `json:"channel"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return old, false
	}
	c := mergePush(in.Config, old)
	if in.ClearToken {
		c.TelegramToken = ""
	}
	if in.ClearSecret {
		c.WebhookSecret = ""
	}
	if p, isStr := v.(*string); isStr {
		*p = in.Channel
	}
	return c, true
}

func (s *Server) putPush(w http.ResponseWriter, r *http.Request) {
	c, good := s.readPush(w, r, nil)
	if !good {
		return
	}
	if err := push.Save(s.St, c); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.getPush(w, r)
}

// testPush envía un mensaje de prueba con los ajustes del formulario (sin guardarlos).
func (s *Server) testPush(w http.ResponseWriter, r *http.Request) {
	var channel string
	c, good := s.readPush(w, r, &channel)
	if !good {
		return
	}
	n := &push.Notifier{St: s.St, Mail: s.Send, TelegramAPI: s.TelegramAPI}
	if err := n.Test(c, channel); err != nil {
		fail(w, 502, err.Error())
		return
	}
	ok(w, map[string]bool{"ok": true})
}

// sendNow envía ahora el resumen de hoy a los destinatarios configurados.
func (s *Server) sendNow(w http.ResponseWriter, r *http.Request) {
	c, err := notify.Load(s.St)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	if !c.EmailEnabled {
		fail(w, 400, "activa y guarda el correo antes de enviar")
		return
	}
	if err := c.Validate(); err != nil {
		fail(w, 400, err.Error())
		return
	}
	send := s.Send
	if send == nil {
		send = notify.SMTP
	}
	if err := notify.SendDaily(s.St, c, send, s.now()); err != nil {
		fail(w, 502, err.Error())
		return
	}
	ok(w, map[string]bool{"ok": true})
}

func (s *Server) rowsWithCosts(from, to time.Time) ([]summary.Row, error) {
	rows, err := summary.Range(s.St, from, to)
	if err != nil {
		return nil, err
	}
	return summary.WithCosts(s.St, rows)
}

// stats agrega el resumen diario por día, semana o mes (group=day|week|month).
func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	from, to, err := s.parseRange(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	group := r.URL.Query().Get("group")
	if group == "" {
		group = "day"
	}
	if !summary.ValidGroup(group) {
		fail(w, 400, "agrupación inválida (day, week o month)")
		return
	}
	rows, err := s.rowsWithCosts(from, to)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, summary.Aggregate(rows, group))
}

// trends devuelve la tendencia mensual (color vs B/N) y la serie de cada impresora (months=1..24, por defecto 12).
func (s *Server) trends(w http.ResponseWriter, r *http.Request) {
	n := 12
	if v := r.URL.Query().Get("months"); v != "" {
		var err error
		if n, err = strconv.Atoi(v); err != nil || n < 1 || n > summary.MaxTrendMonths {
			fail(w, 400, fmt.Sprintf("months debe estar entre 1 y %d", summary.MaxTrendMonths))
			return
		}
	}
	now := s.now()
	from, to := summary.TrendRange(now, n)
	rows, err := s.rowsWithCosts(from, to)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, summary.BuildTrends(rows, now, n))
}

func (s *Server) exportXLSX(w http.ResponseWriter, r *http.Request) {
	from, to, err := s.parseRange(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	rows, err := s.rowsWithCosts(from, to)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	set, _ := s.St.Settings()
	data, err := export.Excel(rows, set.Currency)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	name := fmt.Sprintf("copy-count_%s_%s.xlsx", from.Format("2006-01-02"), to.Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Write(data)
}
