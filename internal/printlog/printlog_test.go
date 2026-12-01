package printlog

import (
	"strings"
	"testing"
	"time"
)

const cupsLog = `HP_Laser ana 12 [05/Dec/2026:10:12:01 +0000] 1 1 - pc-ana informe.pdf - one-sided
HP_Laser ana 12 [05/Dec/2026:10:12:02 +0000] 2 1 - pc-ana informe.pdf - one-sided
HP_Laser ana 12 [05/Dec/2026:10:12:02 +0000] total 2 - pc-ana informe.pdf - -
Epson_L3250 luis 13 [05/Dec/2026:11:00:00 +0000] 1 3 - pc-luis foto.png - -
Epson_L3250 luis 13 [05/Dec/2026:11:00:01 +0000] 2 3 - pc-luis foto.png - -
# comentario
esto no es una línea válida
HP_Laser ana 99 [fecha mala] 1 1 - x y - -
`

func TestParseCUPS(t *testing.T) {
	res, err := ParseCUPS(strings.NewReader(cupsLog))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Jobs) != 2 || res.Skipped != 2 {
		t.Fatalf("%+v", res)
	}
	a, l := res.Jobs[0], res.Jobs[1]
	if a.User != "ana" || a.Printer != "HP_Laser" || a.Pages != 2 || a.Ref != "12" || a.Doc != "informe.pdf" || a.Source != "cups" {
		t.Errorf("con total: %+v", a)
	}
	if l.User != "luis" || l.Pages != 6 { // 2 páginas × 3 copias, sin línea total
		t.Errorf("sin total: %+v", l)
	}
	if want := time.Date(2026, 12, 5, 10, 12, 1, 0, time.UTC).Unix(); a.TS != want {
		t.Errorf("fecha: %d != %d", a.TS, want)
	}
}

func TestParseCSVVariants(t *testing.T) {
	en := "\xEF\xBB\xBFTime,User,Printer,Pages,Document\n2026-12-05T10:00:00,ana,HP,4,informe\n2026-12-05 11:00:00,\"luis, M\",Epson,2,\n,x,y,3,z\n2026-12-05T12:00:00,eva,HP,0,cero\n"
	res, err := ParseCSV(strings.NewReader(en), time.UTC)
	if err != nil || len(res.Jobs) != 2 || res.Skipped != 2 {
		t.Fatalf("%+v %v", res, err)
	}
	if res.Jobs[1].User != "luis, M" || res.Jobs[0].Pages != 4 || res.Jobs[0].Source != "csv" || res.Jobs[0].Ref != "informe" {
		t.Errorf("%+v", res.Jobs)
	}
	es := "Fecha;Usuario;Impresora;Páginas;Documento;JobId\n05/12/2026 10:00:00;ana;HP;4;informe;77\n"
	res, err = ParseCSV(strings.NewReader(es), time.UTC)
	if err != nil || len(res.Jobs) != 1 || res.Jobs[0].Ref != "77" || res.Jobs[0].TS != time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC).Unix() {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := ParseCSV(strings.NewReader("a,b\n1,2\n"), time.UTC); err == nil || !strings.Contains(err.Error(), "falta la columna") {
		t.Fatalf("cabecera inválida: %v", err)
	}
	if _, err := ParseCSV(strings.NewReader(""), time.UTC); err == nil {
		t.Fatal("vacío debía fallar")
	}
}
