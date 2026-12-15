package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/export-services-gst-lut-helper/internal/exportsvc"
)

func TestOpenStoreLeavesNothingBehindUntilSomethingIsSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the data file was created just by opening it")
	}
	if store.Path() != path {
		t.Errorf("Path() = %q, want the absolute path %q", store.Path(), path)
	}
}

func TestWriteThenReopenKeepsEverything(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	if err := store.Write(func(r *exportsvc.Register) error {
		r.Business = exportsvc.Business{LegalName: "Vayu Design LLP", GSTIN: "29AAPFU0939F1Z5"}
		if _, err := r.PutLUT(exportsvc.LUT{FinancialYear: 2026, ARN: "AD1", FiledOn: exportsvc.MustParseDate("2026-04-02")}); err != nil {
			return err
		}
		if _, err := r.PutInvoice(exportsvc.Invoice{
			Number: "INV-1", Date: exportsvc.MustParseDate("2026-04-10"), Client: "Acme",
			Currency: "USD", ForeignMinor: 500000, INRPaise: 41500000, Route: exportsvc.RouteLUT,
		}); err != nil {
			return err
		}
		if _, err := r.PutRemittance(exportsvc.Remittance{
			Ref: "FIRC-1", Date: exportsvc.MustParseDate("2026-05-20"), Remitter: "Acme",
			Currency: "USD", GrossMinor: 300000,
		}); err != nil {
			return err
		}
		if err := r.Allocate(exportsvc.Allocation{Remittance: "FIRC-1", Invoice: "INV-1", Minor: 300000}); err != nil {
			return err
		}
		return r.SetChecklistItem(2026, "witnesses", true)
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("the data file was not written: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("the data file is %v; it holds somebody's client list and should be owner-only", mode)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopening: %v", err)
	}
	reopened.Read(func(r *exportsvc.Register) {
		if r.Business.LegalName != "Vayu Design LLP" {
			t.Errorf("business = %+v", r.Business)
		}
		if len(r.Invoices) != 1 || len(r.Remittances) != 1 || len(r.Allocations) != 1 {
			t.Errorf("%d invoices, %d receipts, %d mappings", len(r.Invoices), len(r.Remittances), len(r.Allocations))
		}
		if got := r.AllocatedToInvoice("INV-1"); got != 300000 {
			t.Errorf("the mapping did not survive: %s", exportsvc.FormatMinor(got))
		}
		if done, _ := r.ChecklistProgress(2026); done != 1 {
			t.Errorf("the checklist tick did not survive: %d", done)
		}
		if _, ok := r.FindLUT(2026); !ok {
			t.Error("the LUT did not survive")
		}
	})
}

func TestAFailedWriteChangesNothingOnDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	store, _ := OpenStore(path)
	if err := store.Write(func(r *exportsvc.Register) error {
		_, err := r.PutInvoice(exportsvc.Invoice{
			Number: "INV-1", Date: exportsvc.MustParseDate("2026-04-10"), Client: "Acme",
			Currency: "USD", ForeignMinor: 500000, INRPaise: 1, Route: exportsvc.RouteLUT,
		})
		return err
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading: %v", err)
	}

	// An edit the domain refuses must not be saved.
	err = store.Write(func(r *exportsvc.Register) error {
		_, err := r.PutInvoice(exportsvc.Invoice{Number: "", Date: exportsvc.Today()})
		return err
	})
	if err == nil {
		t.Fatal("an invoice with no number was accepted")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading: %v", err)
	}
	if string(before) != string(after) {
		t.Error("a refused edit changed the data file")
	}
}

func TestOpenStoreRefusesAFileThatIsNotJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte("this is not JSON"), 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Error("a data file that is not JSON was opened; it would be overwritten on the first save")
	}
	// An empty file is fine: it is what an interrupted first save leaves.
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	if _, err := OpenStore(path); err != nil {
		t.Errorf("an empty data file should open as an empty register: %v", err)
	}
}

func TestReplaceKeepsTheSettingsAndDropsTheMappings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	store, _ := OpenStore(path)
	if err := store.Write(func(r *exportsvc.Register) error {
		r.Settings.FEMAMonths = 15
		if _, err := r.PutInvoice(exportsvc.Invoice{
			Number: "INV-1", Date: exportsvc.MustParseDate("2026-04-10"), Client: "Acme",
			Currency: "USD", ForeignMinor: 500000, INRPaise: 41500000, Route: exportsvc.RouteLUT,
		}); err != nil {
			return err
		}
		if _, err := r.PutRemittance(exportsvc.Remittance{
			Ref: "FIRC-1", Date: exportsvc.MustParseDate("2026-05-20"), Remitter: "Acme",
			Currency: "USD", GrossMinor: 300000,
		}); err != nil {
			return err
		}
		return r.Allocate(exportsvc.Allocation{Remittance: "FIRC-1", Invoice: "INV-1", Minor: 300000})
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}

	if err := store.ReplaceInvoices([]exportsvc.Invoice{{
		Number: "INV-2", Date: exportsvc.MustParseDate("2026-06-01"), Client: "Globex",
		Currency: "EUR", ForeignMinor: 100000, INRPaise: 9000000, Route: exportsvc.RouteLUT,
	}}); err != nil {
		t.Fatalf("ReplaceInvoices: %v", err)
	}
	store.Read(func(r *exportsvc.Register) {
		if len(r.Invoices) != 1 || r.Invoices[0].Number != "INV-2" {
			t.Errorf("invoices = %+v", r.Invoices)
		}
		if len(r.Allocations) != 0 {
			t.Error("the mappings pointed at an invoice that has gone")
		}
		if len(r.Remittances) != 1 {
			t.Error("the receipts themselves should stay: the money did arrive")
		}
		if r.Settings.FEMAMonths != 15 {
			t.Errorf("a CSV of invoices says nothing about the settings, got %d months", r.Settings.FEMAMonths)
		}
	})
}
