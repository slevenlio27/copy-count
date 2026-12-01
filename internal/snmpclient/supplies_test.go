package snmpclient

import (
	"fmt"
	"testing"

	"github.com/slevenlio27/copy-count/internal/snmpmock"
	"github.com/slevenlio27/copy-count/internal/store"
)

func addSupply(a *snmpmock.Agent, i int, name string, class, colorant, max, level int64) {
	n := fmt.Sprint(i)
	a.SetString(oidSupDesc+n, name)
	a.SetInt(oidSupClass+n, class)
	a.SetInt(oidSupColorant+n, colorant)
	a.SetInt(oidSupMax+n, max)
	a.SetInt(oidSupLevel+n, level)
}

func TestSuppliesLevels(t *testing.T) {
	a := snmpmock.New("public")
	addr, err := a.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	addSupply(a, 1, "Black Toner", 3, 1, 100, 80)
	addSupply(a, 2, "Cyan Toner", 3, 2, 3000, 300)     // 10 %
	addSupply(a, 3, "Waste Toner Box", 4, 0, 200, 190) // 95 % lleno
	addSupply(a, 4, "Yellow Toner", 3, 3, 100, -3)     // queda, cantidad desconocida
	a.SetString(oidColorant+"1", "black")
	a.SetString(oidColorant+"2", "Cyan")
	a.SetString(oidColorant+"3", "yellow")
	got, err := Supplies(store.Printer{Host: addr, Community: "public"}, 0)
	if err != nil || len(got) != 4 {
		t.Fatalf("%+v %v", got, err)
	}
	if got[0].Name != "Black Toner" || got[0].Color != "black" || got[0].Percent == nil || *got[0].Percent != 80 || got[0].State != "level" {
		t.Errorf("negro: %+v", got[0])
	}
	if got[1].Color != "cyan" || *got[1].Percent != 10 {
		t.Errorf("cian: %+v", got[1])
	}
	if !got[2].Waste || *got[2].Percent != 95 {
		t.Errorf("residuos: %+v", got[2])
	}
	if got[3].Percent != nil || got[3].State != "ok" {
		t.Errorf("sin cantidad: %+v", got[3])
	}
}

// Epson L3250 (EcoTank): en el volcado real, nivel y capacidad valen -2 (desconocido).
func TestSuppliesEpsonEcoTankUnknownLevels(t *testing.T) {
	a := snmpmock.New("public")
	addr, _ := a.Listen("127.0.0.1:0")
	defer a.Close()
	for i, c := range []string{"Black", "Cyan", "Magenta", "Yellow"} {
		addSupply(a, i+1, c+" Ink Bottle", 3, int64(i+1), -2, -2)
		a.SetString(oidColorant+fmt.Sprint(i+1), c)
	}
	got, err := Supplies(store.Printer{Host: addr, Community: "public"}, 0)
	if err != nil || len(got) != 4 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, s := range got {
		if s.Percent != nil || s.State != "unknown" || s.Waste {
			t.Errorf("%+v", s)
		}
	}
	if got[0].Name != "Black Ink Bottle" || got[0].Color != "black" {
		t.Errorf("%+v", got[0])
	}
}

func TestSuppliesNoneAndNoResponse(t *testing.T) {
	a := snmpmock.New("public")
	addr, _ := a.Listen("127.0.0.1:0")
	defer a.Close()
	if got, err := Supplies(store.Printer{Host: addr, Community: "public"}, 0); err != nil || len(got) != 0 {
		t.Fatalf("sin consumibles: %+v %v", got, err)
	}
	if _, err := Supplies(store.Printer{Host: addr, Community: "otra"}, 300_000_000); err == nil {
		t.Fatal("comunidad incorrecta debía fallar")
	}
}
