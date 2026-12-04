package main

import (
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestReadCSVHeadersAndStringNIP(t *testing.T) {
	rows, err := readRows(bytes.NewBufferString("Nama Pegawai,NIP,Jabatan\nPegawai,00123AB,Manager\n"), ".csv")
	if err != nil {
		t.Fatal(err)
	}
	if rows[1][1] != "00123AB" {
		t.Fatalf("NIP lost string formatting: %q", rows[1][1])
	}
}

func TestReadXLSX(t *testing.T) {
	f := excelize.NewFile()
	_ = f.SetSheetName("Sheet1", "Databse KSA RAW")
	_ = f.SetCellValue("Databse KSA RAW", "A1", "Nama Pegawai")
	_ = f.SetCellValue("Databse KSA RAW", "B1", "NIP")
	_ = f.SetCellValue("Databse KSA RAW", "A2", "Pegawai")
	_ = f.SetCellValue("Databse KSA RAW", "B2", "00123AB")
	b, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	rows, sheets, selected, err := readUploadRows(b.Bytes(), ".xlsx", "")
	if err != nil {
		t.Fatal(err)
	}
	if selected != "Databse KSA RAW" || len(sheets) != 1 || rows[1][1] != "00123AB" {
		t.Fatalf("unexpected XLSX read: %v %v %q", sheets, rows, selected)
	}
}

func TestNIPValidationPreservesAlphanumericAndLeadingZeros(t *testing.T) {
	if !validNIP("00123AB") || validNIP("  ") || validNIP("<script>") {
		t.Fatal("NIP validation did not match policy")
	}
}

func TestAutoMapKSAExportHeaders(t *testing.T) {
	headers := []string{"Nomor urut", "Nama Pegawai", "NIP", "Jabatan", "Pendidikan terakhir", "Riwayat assessment", "Hasil asesmen", "Jumlah pembelajaran", "Pembelajaran eligible", "Ragam jabatan", "Jumlah unit/profesi", "Kinerja 2 semester", "Sertifikasi", "Status sertifikasi", "Jumlah sertifikasi", "Sertifikasi eligible", "Indikator T · Pembelajaran eligible", "Indikator U · Ragam jabatan", "Indikator V · Jumlah profesi", "Indikator W · Assessment", "Indikator X · Kinerja", "Indikator Y · Sertifikasi eligible", "Indikator Z · Kehadiran", "Indikator AA · Hukuman disiplin", "Catatan"}
	mapped := autoMap(headers)
	for key, expected := range map[string]int{"no": 0, "name": 1, "nip": 2, "position": 3, "education": 4, "assessmentHistory": 5, "assessment": 6, "learningCount": 7, "learningEligibleCount": 8, "roleRangeCount": 9, "professionCount": 10, "performanceSource": 11, "certifications": 12, "certStatus": 13, "certCount": 14, "certEligibleCount": 15, "indicator_learningEligible": 16, "indicator_roleRange": 17, "indicator_professionCount": 18, "indicator_assessment": 19, "indicator_performance": 20, "indicator_certificationEligible": 21, "indicator_attendance": 22, "indicator_disciplinary": 23, "note": 24} {
		if mapped[key] != expected {
			t.Errorf("%s mapped to %d, want %d (mapping: %#v)", key, mapped[key], expected, mapped)
		}
	}
}

func TestIndicatorRangesFollowWorkbook(t *testing.T) {
	if err := validateIndicatorValues(map[string]any{"performance": 150.0, "attendance": 100.0}); err != nil {
		t.Fatalf("valid indicator values rejected: %v", err)
	}
	if err := validateIndicatorValues(map[string]any{"attendance": 101.0}); err == nil {
		t.Fatal("attendance above 100 should be rejected")
	}
	if err := validateIndicatorValues(map[string]any{"performance": 151.0}); err == nil {
		t.Fatal("performance above rubric maximum should be rejected")
	}
}

func TestNormalizeKSAGroupedHeader(t *testing.T) {
	rows := [][]string{
		{"No", "Nama Pegawai", "NIP", "K", "", "", "S", "", "", "A", ""},
		{"", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "Pembelajaran eligible", "Ragam jabatan", "Jumlah unit", "Hasil assessmen", "Nilai kinerja", "Sertifikasi (eligible)", "Absensi", "HukDis Aktif"},
		{"1", "Pegawai", "00123AB", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "50", "75", "100", "75", "125", "", "100", "100"},
		{"", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "Kriteria penilaian"},
	}
	normalized := normalizeKSAGroupedRows(rows)
	if len(normalized) != 2 {
		t.Fatalf("expected one header and one employee row, got %d rows", len(normalized))
	}
	mapped := autoMap(normalized[0])
	for key, expected := range map[string]int{"no": 0, "name": 1, "nip": 2, "indicator_learningEligible": 19, "indicator_roleRange": 20, "indicator_professionCount": 21, "indicator_assessment": 22, "indicator_performance": 23, "indicator_certificationEligible": 24, "indicator_attendance": 25, "indicator_disciplinary": 26} {
		if mapped[key] != expected {
			t.Errorf("%s mapped to %d, want %d; headers=%v", key, mapped[key], expected, normalized[0])
		}
	}
}

func TestImportFirstDataRowRespectsGroupedKSAHeaders(t *testing.T) {
	if got := importFirstDataRow("Databse KSA", []string{"No", "Nama", "NIP", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "Indikator T · Pembelajaran eligible"}); got != 3 {
		t.Fatalf("grouped KSA data should begin on Excel row 3, got %d", got)
	}
	if got := importFirstDataRow("Databse KSA RAW", []string{"No", "Nama", "NIP"}); got != 2 {
		t.Fatalf("RAW data should begin on Excel row 2, got %d", got)
	}
}
