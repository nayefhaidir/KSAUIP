package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

func testApp(t *testing.T) *App {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:ksa-api-test?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&User{}, &Role{}, &Permission{}, &Employee{}, &RawRecord{}, &AuditLog{}, &ImportJob{}, &ImportJobRow{}, &Finding{}, &ValidationRun{}, &Criteria{}, &ScoringSnapshot{}, &AssessmentPeriod{}, &PeriodAssessment{}, &SyncEvent{}); err != nil {
		t.Fatal(err)
	}
	app := &App{db: db, secret: []byte("test-secret-which-is-long-enough-32chars"), source: map[string]any{}}
	app.seed("../source-data.json", "test-admin", "Test-password-2026!")
	return app
}
func TestAPIAuthAndWorkbookSeed(t *testing.T) {
	app := testApp(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/login", app.login)
	mux.HandleFunc("/api/v1/", app.auth(app.routes))
	login := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"username":"test-admin","password":"Test-password-2026!"}`))
	loginRec := httptest.NewRecorder()
	mux.ServeHTTP(loginRec, login)
	if loginRec.Code != 200 {
		t.Fatalf("login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}

	var body struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginRec.Body.Bytes(), &body); err != nil || body.Token == "" {
		t.Fatalf("missing JWT: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/employees?limit=200", nil)
	req.Header.Set("Authorization", "Bearer "+body.Token)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("employees endpoint failed: %d %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &payload)
	if payload.Total != 61 {
		t.Fatalf("expected 61 seeded employees, got %d", payload.Total)
	}
}

func TestEmployeeExportsContainDatabaseRows(t *testing.T) {
	app := testApp(t)
	user := User{Username: "test-admin", Role: "administrator"}

	csvRequest := httptest.NewRequest(http.MethodGet, "/api/v1/employees/export?format=csv", nil)
	csvRequest = csvRequest.WithContext(contextWith(csvRequest, user))
	csvResponse := httptest.NewRecorder()
	app.exportEmployees(csvResponse, csvRequest)
	if csvResponse.Code != http.StatusOK {
		t.Fatalf("CSV export failed: %d %s", csvResponse.Code, csvResponse.Body.String())
	}
	csvRows, err := csv.NewReader(csvResponse.Body).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(csvRows) != 62 {
		t.Fatalf("CSV should contain a header and all 61 employees, got %d rows", len(csvRows))
	}
	if csvRows[0][1] != "Nama Pegawai" || csvRows[1][1] == "" || csvRows[1][2] == "" {
		t.Fatalf("CSV is missing employee data: header=%q first row=%q", csvRows[0], csvRows[1])
	}

	xlsxRequest := httptest.NewRequest(http.MethodGet, "/api/v1/employees/export?format=xlsx", nil)
	xlsxRequest = xlsxRequest.WithContext(contextWith(xlsxRequest, user))
	xlsxResponse := httptest.NewRecorder()
	app.exportEmployees(xlsxResponse, xlsxRequest)
	if xlsxResponse.Code != http.StatusOK {
		t.Fatalf("Excel export failed: %d %s", xlsxResponse.Code, xlsxResponse.Body.String())
	}
	workbook, err := excelize.OpenReader(bytes.NewReader(xlsxResponse.Body.Bytes()))
	if err != nil {
		t.Fatalf("Excel export is not a valid workbook: %v", err)
	}
	defer workbook.Close()
	sheetRows, err := workbook.GetRows("Database Pegawai")
	if err != nil {
		t.Fatal(err)
	}
	if len(sheetRows) != 62 {
		t.Fatalf("Excel should contain a header and all 61 employees, got %d rows", len(sheetRows))
	}
	if sheetRows[0][1] != "Nama Pegawai" || sheetRows[1][1] == "" || sheetRows[1][2] == "" {
		t.Fatalf("Excel is missing employee data: header=%q first row=%q", sheetRows[0], sheetRows[1])
	}
}

func TestDatabaseBackupRestoreIsCompleteAndValidated(t *testing.T) {
	app := testApp(t)
	var before Employee
	if err := app.db.First(&before).Error; err != nil {
		t.Fatal(err)
	}
	var admin User
	if err := app.db.Where("username = ?", "test-admin").First(&admin).Error; err != nil {
		t.Fatal(err)
	}

	backupRequest := httptest.NewRequest(http.MethodGet, "/api/v1/data/backup", nil)
	backupRequest = backupRequest.WithContext(contextWith(backupRequest, admin))
	backupResponse := httptest.NewRecorder()
	app.createDatabaseBackup(backupResponse, backupRequest)
	if backupResponse.Code != http.StatusOK {
		t.Fatalf("backup failed: %d %s", backupResponse.Code, backupResponse.Body.String())
	}
	var archive backupArchive
	if err := json.Unmarshal(backupResponse.Body.Bytes(), &archive); err != nil {
		t.Fatal(err)
	}
	if archive.Format != databaseBackupFormat || archive.Counts["employees"] != 61 {
		t.Fatalf("backup is missing expected database data: format=%q employee count=%d", archive.Format, archive.Counts["employees"])
	}
	if !strings.Contains(backupResponse.Body.String(), admin.PasswordHash) {
		t.Fatal("backup must include the complete user table, including password hashes")
	}
	if err := app.db.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Employee{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.db.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&SyncEvent{}).Error; err != nil {
		t.Fatal(err)
	}

	restoreRequest := httptest.NewRequest(http.MethodPost, "/api/v1/data/restore", strings.NewReader(backupResponse.Body.String()))
	restoreRequest = restoreRequest.WithContext(contextWith(restoreRequest, admin))
	restoreResponse := httptest.NewRecorder()
	app.restoreDatabase(restoreResponse, restoreRequest)
	if restoreResponse.Code != http.StatusOK {
		t.Fatalf("restore failed: %d %s", restoreResponse.Code, restoreResponse.Body.String())
	}
	var restored Employee
	if err := app.db.First(&restored, before.ID).Error; err != nil {
		t.Fatal(err)
	}
	if restored.Indicators != before.Indicators || restored.PerformanceRatings != before.PerformanceRatings || restored.ScoringSource != before.ScoringSource {
		t.Fatal("restore did not preserve employee fields excluded from public JSON responses")
	}
	var restoredUser User
	if err := app.db.First(&restoredUser, admin.ID).Error; err != nil || restoredUser.PasswordHash != admin.PasswordHash {
		t.Fatalf("restore did not preserve user credentials: %v", err)
	}
	nextUser := User{Username: "after-restore", PasswordHash: "test-hash", Role: "viewer"}
	if err := app.db.Create(&nextUser).Error; err != nil || nextUser.ID <= admin.ID {
		t.Fatalf("database ID sequence was not usable after restore: id=%d error=%v", nextUser.ID, err)
	}

	invalidArchive := archive
	invalidArchive.Tables = make(map[string][]map[string]any, len(archive.Tables))
	for table, rows := range archive.Tables {
		invalidArchive.Tables[table] = rows
	}
	invalidArchive.Tables["employees"] = append(invalidArchive.Tables["employees"], map[string]any{"unexpected_column": "invalid"})
	invalidArchive.Counts["employees"]++
	invalidBody, err := json.Marshal(invalidArchive)
	if err != nil {
		t.Fatal(err)
	}
	invalidRequest := httptest.NewRequest(http.MethodPost, "/api/v1/data/restore", bytes.NewReader(invalidBody))
	invalidRequest = invalidRequest.WithContext(contextWith(invalidRequest, admin))
	invalidResponse := httptest.NewRecorder()
	app.restoreDatabase(invalidResponse, invalidRequest)
	if invalidResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid backup should be rejected before restore: %d %s", invalidResponse.Code, invalidResponse.Body.String())
	}
	var count int64
	if err := app.db.Model(&Employee{}).Count(&count).Error; err != nil || count != 61 {
		t.Fatalf("invalid backup changed existing employee data: count=%d error=%v", count, err)
	}

	viewerRequest := httptest.NewRequest(http.MethodGet, "/api/v1/data/backup", nil)
	viewerRequest = viewerRequest.WithContext(contextWith(viewerRequest, User{Username: "reader", Role: "viewer"}))
	viewerResponse := httptest.NewRecorder()
	app.createDatabaseBackup(viewerResponse, viewerRequest)
	if viewerResponse.Code != http.StatusForbidden {
		t.Fatalf("viewer should not be able to download database backups: got %d", viewerResponse.Code)
	}
}

func TestGoogleSyncStatusIsAvailableWithoutExposingSheetID(t *testing.T) {
	app := testApp(t)
	event := SyncEvent{
		Provider:      "google_sheets",
		Operation:     "push",
		Status:        "success",
		SpreadsheetID: "private-spreadsheet-id",
		Rows:          61,
		Message:       "61 record dikirim.",
		Actor:         "test-admin",
	}
	if err := app.db.Create(&event).Error; err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/google/status", nil)
	request = request.WithContext(contextWith(request, User{Username: "reader", Role: "viewer"}))
	response := httptest.NewRecorder()
	app.googleSyncStatus(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("viewer should be able to read sync status: %d %s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), event.SpreadsheetID) || strings.Contains(response.Body.String(), event.Actor) {
		t.Fatal("sync status response should not expose spreadsheet identifiers or actor details")
	}
	var payload struct {
		Last map[string]any `json:"last"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Last["status"] != "success" || payload.Last["operation"] != "push" {
		t.Fatalf("sync status did not return the latest operation: %#v", payload.Last)
	}
}

func TestOverviewReturnsIndicatorMaximumAndSemesterCoverage(t *testing.T) {
	app := testApp(t)
	rec := httptest.NewRecorder()
	app.overview(rec, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/overview", nil))
	var payload struct {
		TotalEmployees          int                       `json:"totalEmployees"`
		IndicatorAverages       map[string]map[string]any `json:"indicatorAverages"`
		PerformanceDistribution []map[string]any          `json:"performanceDistribution"`
		AssessmentResults       map[string]int            `json:"assessmentResults"`
		AllIndicatorsComplete   int                       `json:"allIndicatorsComplete"`
		ScoredEmployees         int                       `json:"scoredEmployees"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.TotalEmployees != 61 {
		t.Fatalf("unexpected employee count: %d", payload.TotalEmployees)
	}
	if payload.ScoredEmployees != 61 || payload.AllIndicatorsComplete != 60 {
		t.Fatalf("calculable scores must be distinguished from complete eight-indicator records: scored=%d allIndicators=%d", payload.ScoredEmployees, payload.AllIndicatorsComplete)
	}
	assessmentCount := 0
	for _, count := range payload.AssessmentResults {
		assessmentCount += count
	}
	if assessmentCount != payload.TotalEmployees || payload.AssessmentResults["unavailable"] == 0 {
		t.Fatalf("assessment result chart must account for unavailable results: %#v", payload.AssessmentResults)
	}
	if maximum := num(payload.IndicatorAverages["performance"]["max"]); maximum != 125 {
		t.Fatalf("expected current performance maximum 125, got %v", maximum)
	}
	if len(payload.IndicatorAverages) != 8 {
		t.Fatalf("expected data for all eight indicators, got %d", len(payload.IndicatorAverages))
	}
	for key, indicator := range payload.IndicatorAverages {
		if num(indicator["count"]) == 0 || indicator["mean"] == nil {
			t.Errorf("indicator %s has no values for the overview charts: %#v", key, indicator)
		}
	}
	if len(payload.PerformanceDistribution) != 2 || payload.PerformanceDistribution[0]["semester"] != "Semester 1" || payload.PerformanceDistribution[1]["semester"] != "Semester 2" {
		t.Fatalf("unexpected semester rating distribution: %#v", payload.PerformanceDistribution)
	}
	for _, semester := range payload.PerformanceDistribution {
		total := num(semester["A"]) + num(semester["B"]) + num(semester["C"]) + num(semester["blank"])
		if total != 61 {
			t.Fatalf("semester distribution should cover all employees, got %v", total)
		}
	}
}

func TestDataQualityReportsPerIndicatorCoverageAndFormulaConsistency(t *testing.T) {
	app := testApp(t)
	rec := httptest.NewRecorder()
	app.dataQualitySummary(rec, httptest.NewRequest(http.MethodGet, "/api/v1/data-quality/summary", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		EmployeeCount  int              `json:"employeeCount"`
		Indicators     []map[string]any `json:"indicators"`
		Reconciliation map[string]any   `json:"reconciliation"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.EmployeeCount != 61 || len(payload.Indicators) != 8 {
		t.Fatalf("unexpected quality summary: %#v", payload)
	}
	byKey := map[string]map[string]any{}
	for _, item := range payload.Indicators {
		byKey[str(item["key"])] = item
	}
	if num(byKey["certificationEligible"]["valid"]) != 60 || num(byKey["certificationEligible"]["missing"]) != 1 || num(byKey["certificationEligible"]["denominator"]) != 61 {
		t.Fatalf("missing Y observation must be explicit: %#v", byKey["certificationEligible"])
	}
	if num(payload.Reconciliation["formulaMismatches"]) != 0 {
		t.Fatalf("seeded scores should match active formula: %#v", payload.Reconciliation)
	}
}

func TestEmployeePositionFilterUsesExactDatabaseField(t *testing.T) {
	app := testApp(t)
	var employee Employee
	if err := app.db.Where("trim(position) <> ''").First(&employee).Error; err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/employees", nil)
	query := req.URL.Query()
	query.Set("position", employee.Position)
	query.Set("limit", "200")
	req.URL.RawQuery = query.Encode()
	rec := httptest.NewRecorder()
	app.listEmployees(rec, req)
	var payload struct {
		Data  []Employee `json:"data"`
		Total int        `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Total == 0 {
		t.Fatal("expected at least one employee for selected position")
	}
	for _, row := range payload.Data {
		if row.Position != employee.Position {
			t.Fatalf("position filter leaked other role %q", row.Position)
		}
	}
}
func TestAPIRejectsMissingJWT(t *testing.T) {
	app := testApp(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/", app.auth(app.routes))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/employees", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthorized, got %d", rec.Code)
	}
}

func TestGooglePullUpdatesDatabaseAndRecalculatesScores(t *testing.T) {
	app := testApp(t)
	row := make([]any, len(googleEmployeeHeaders))
	for i := range row {
		row[i] = ""
	}
	set := func(header string, value any) {
		for i, name := range googleEmployeeHeaders {
			if name == header {
				row[i] = value
				return
			}
		}
		t.Fatalf("missing header %q", header)
	}
	set("Nama Pegawai", "Sinkronisasi Uji")
	set("NIP", "SYNC-TEST-001")
	set("Jabatan", "Analis")
	set("Indikator T · Pembelajaran eligible", 80)
	set("Indikator U · Ragam jabatan", 90)
	set("Indikator V · Jumlah profesi", 100)
	set("Indikator W · Assessment", 90)
	set("Indikator X · Kinerja", 100)
	set("Indikator Y · Sertifikasi eligible", 80)
	set("Indikator Z · Kehadiran", 70)
	set("Indikator AA · Hukuman disiplin", 90)
	body, _ := json.Marshal(map[string]any{"spreadsheetId": "test-sheet", "range": "Database Pegawai!A:AE", "values": [][]any{anyRow(googleEmployeeHeaders), row}})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/google/pull", strings.NewReader(string(body)))
	req = req.WithContext(contextWith(req, User{ID: 1, Username: "test-admin", Role: "administrator"}))
	rec := httptest.NewRecorder()
	app.googlePull(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull failed: %d %s", rec.Code, rec.Body.String())
	}
	var employee Employee
	if err := app.db.Where("n_ip = ?", "SYNC-TEST-001").First(&employee).Error; err != nil {
		t.Fatal(err)
	}
	if !employee.ScoringComplete || math.Abs(employee.K-90) > 1e-8 || math.Abs(employee.S-90) > 1e-8 || math.Abs(employee.A-80) > 1e-8 || math.Abs(employee.Final-88) > 1e-8 || employee.Classification != "I" {
		t.Fatalf("unexpected calculated scores: %+v", employee)
	}
	if err := app.db.Where("n_ip = ?", "SYNC-TEST-001").First(&RawRecord{}).Error; err != nil {
		t.Fatalf("live database row was not mirrored to source record: %v", err)
	}
	overview := httptest.NewRecorder()
	app.overview(overview, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/overview", nil))
	var summary struct {
		Total int `json:"totalEmployees"`
	}
	if err := json.Unmarshal(overview.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.Total != 62 {
		t.Fatalf("overview did not reflect the database: got %d employees", summary.Total)
	}
}

func TestBulkDeleteRequiresAdminAndExplicitDeleteAllConfirmation(t *testing.T) {
	app := testApp(t)
	request := func(role, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/employees/bulk-delete", strings.NewReader(body))
		r = r.WithContext(contextWith(r, User{ID: 1, Username: "test-admin", Role: role}))
		w := httptest.NewRecorder()
		app.bulkDeleteEmployees(w, r)
		return w
	}
	if w := request("viewer", `{"all":true,"confirmation":"HAPUS SEMUA PEGAWAI"}`); w.Code != http.StatusForbidden {
		t.Fatalf("viewer delete should be rejected, got %d", w.Code)
	}
	if w := request("administrator", `{"all":true,"confirmation":"HAPUS"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("weak confirmation should be rejected, got %d", w.Code)
	}
	if w := request("administrator", `{"all":true,"confirmation":"HAPUS SEMUA PEGAWAI"}`); w.Code != http.StatusOK {
		t.Fatalf("confirmed delete failed: %d %s", w.Code, w.Body.String())
	}
	var total int64
	app.db.Model(&Employee{}).Count(&total)
	if total != 0 {
		t.Fatalf("expected database to be empty, got %d", total)
	}
}
