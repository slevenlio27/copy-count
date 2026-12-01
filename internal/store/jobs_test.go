package store

import "testing"

func TestPrintJobsDedupAndReports(t *testing.T) {
	st, _ := Open(":memory:")
	defer st.Close()
	jobs := []PrintJob{
		{TS: 1000, User: "ana", Printer: "HP", Pages: 10, Ref: "1", Source: "cups"},
		{TS: 2000, User: "ana", Printer: "Epson", Pages: 5, Ref: "2", Source: "cups"},
		{TS: 3000, User: "luis", Printer: "HP", Pages: 20, Ref: "3", Source: "cups"},
		{TS: 9000, User: "eva", Printer: "HP", Pages: 99, Ref: "4", Source: "cups"}, // fuera del rango
		{TS: 1, User: "", Printer: "HP", Pages: 1},                                  // inválido
	}
	if n, err := st.AddPrintJobs(jobs); err != nil || n != 4 {
		t.Fatalf("%d %v", n, err)
	}
	if n, _ := st.AddPrintJobs(jobs); n != 0 {
		t.Fatalf("reimportar no debe duplicar: %d", n)
	}
	u, _ := st.JobReport(0, 5000, "user")
	if len(u) != 2 || u[0].Key != "luis" || u[0].Pages != 20 || u[1].Key != "ana" || u[1].Pages != 15 || u[1].Jobs != 2 {
		t.Fatalf("%+v", u)
	}
	p, _ := st.JobReport(0, 5000, "printer")
	if len(p) != 2 || p[0].Key != "HP" || p[0].Pages != 30 {
		t.Fatalf("%+v", p)
	}
	st.SetUserDept("ana", "Ventas")
	st.SetUserDept("luis", " Ventas ")
	d, _ := st.JobReport(0, 5000, "department")
	if len(d) != 1 || d[0].Key != "Ventas" || d[0].Pages != 35 {
		t.Fatalf("%+v", d)
	}
	st.SetUserDept("ana", "")
	d, _ = st.JobReport(0, 10000, "department")
	if len(d) != 2 || d[1].Key != NoDept && d[0].Key != NoDept {
		t.Fatalf("sin departamento: %+v", d)
	}
	if us, _ := st.JobUsers(); len(us) != 3 {
		t.Fatalf("%+v", us)
	}
	if _, err := st.JobReport(0, 1, "x"); err == nil {
		t.Fatal("agrupación inválida")
	}
	if st.SetUserDept("", "x") == nil {
		t.Fatal("usuario vacío")
	}
}
