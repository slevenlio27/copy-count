package web

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"github.com/slevenlio27/copy-count/internal/billing"
	"github.com/slevenlio27/copy-count/internal/store"
)

func (s *Server) getBusiness(w http.ResponseWriter, r *http.Request) {
	b, err := s.St.Business()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, b)
}

func (s *Server) putBusiness(w http.ResponseWriter, r *http.Request) {
	var in store.Business
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	if err := s.St.SetBusiness(in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.getBusiness(w, r)
}

func (s *Server) listClients(w http.ResponseWriter, r *http.Request) {
	cs, err := s.St.Clients()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, cs)
}

func (s *Server) addClient(w http.ResponseWriter, r *http.Request) {
	var in store.Client
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	if _, err := s.St.AddClient(in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.listClients(w, r)
}

func (s *Server) putClient(w http.ResponseWriter, r *http.Request) {
	id, good := pathID(r)
	if !good {
		fail(w, 400, "id inválido")
		return
	}
	var in store.Client
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil {
		fail(w, 400, "JSON inválido")
		return
	}
	in.ID = id
	if err := s.St.UpdateClient(in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.listClients(w, r)
}

func (s *Server) deleteClient(w http.ResponseWriter, r *http.Request) {
	id, good := pathID(r)
	if !good {
		fail(w, 400, "id inválido")
		return
	}
	if err := s.St.DeleteClient(id); err != nil {
		fail(w, 500, err.Error())
		return
	}
	s.listClients(w, r)
}

var nonFile = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// clientReceipt descarga el recibo PDF de un cliente (from, to y lang opcionales).
func (s *Server) clientReceipt(w http.ResponseWriter, r *http.Request) {
	id, good := pathID(r)
	if !good {
		fail(w, 400, "id inválido")
		return
	}
	from, to, err := s.parseRange(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	lang := r.URL.Query().Get("lang")
	if lang != "" && !billing.ValidLang(lang) {
		fail(w, 400, "idioma inválido (es, en, pt o fr)")
		return
	}
	rc, err := billing.Build(s.St, id, from, to, s.now())
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	data, err := rc.PDF(lang)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	name := nonFile.ReplaceAllString(strings.ToLower(rc.Client.Name), "_")
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+rc.Number+"_"+name+`.pdf"`)
	w.Write(data)
}
