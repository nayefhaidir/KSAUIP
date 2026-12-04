package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"github.com/xuri/excelize/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type User struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Username     string    `gorm:"uniqueIndex" json:"username"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"createdAt"`
}

func descriptiveStatistics(values []float64, denominator int) map[string]any {
	valid := append([]float64(nil), values...)
	sort.Float64s(valid)
	n := len(valid)
	var mean, median, minValue, maxValue, sd any
	if n > 0 {
		sum := 0.0
		for _, value := range valid {
			sum += value
		}
		m := sum / float64(n)
		mean, minValue, maxValue = m, valid[0], valid[n-1]
		if n%2 == 1 {
			median = valid[n/2]
		} else {
			median = (valid[n/2-1] + valid[n/2]) / 2
		}
		variance := 0.0
		for _, value := range valid {
			variance += (value - m) * (value - m)
		}
		sd = math.Sqrt(variance / float64(n)) // Population standard deviation for the selected database population.
	}
	missing := denominator - n
	if missing < 0 {
		missing = 0
	}
	return map[string]any{"mean": mean, "median": median, "min": minValue, "max": maxValue, "sdPopulation": sd, "n": n, "missing": missing, "denominator": denominator}
}

func employeeIndicators(e Employee) map[string]any {
	var indicators map[string]any
	_ = json.Unmarshal([]byte(e.Indicators), &indicators)
	return indicators
}

type Role struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"uniqueIndex" json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
}
type Permission struct {
	ID          uint   `gorm:"primaryKey" json:"id"`
	Code        string `gorm:"uniqueIndex" json:"code"`
	Description string `json:"description"`
}
type Employee struct {
	ID                    uint           `gorm:"primaryKey" json:"id"`
	SourceID              string         `gorm:"uniqueIndex" json:"sourceId"`
	No                    int            `json:"no"`
	Name                  string         `gorm:"index" json:"name"`
	NIP                   string         `gorm:"uniqueIndex" json:"nip"`
	Position              string         `json:"position"`
	Education             string         `json:"education"`
	AssessmentHistory     string         `json:"assessmentHistory"`
	AssessmentAttended    *bool          `json:"assessmentAttended"`
	AssessmentDate        string         `json:"assessmentDate"`
	Assessment            string         `json:"assessment"`
	LearningCount         any            `gorm:"serializer:json" json:"learningCount"`
	LearningEligibleCount any            `gorm:"serializer:json" json:"learningEligibleCount"`
	RoleRangeCount        any            `gorm:"serializer:json" json:"roleRangeCount"`
	ProfessionCount       any            `gorm:"serializer:json" json:"professionCount"`
	PerformanceSource     string         `json:"performanceSource"`
	PerformanceRatings    string         `gorm:"type:text" json:"-"`
	Certifications        string         `gorm:"type:text" json:"certifications"`
	CertificationItems    string         `gorm:"type:text" json:"-"`
	CertStatus            string         `json:"certStatus"`
	CertCount             any            `gorm:"serializer:json" json:"certCount"`
	CertEligibleCount     any            `gorm:"serializer:json" json:"certEligibleCount"`
	Note                  string         `json:"note"`
	Indicators            string         `gorm:"type:text" json:"-"`
	K                     float64        `json:"K"`
	S                     float64        `json:"S"`
	A                     float64        `json:"A"`
	Final                 float64        `json:"final"`
	Classification        string         `gorm:"index" json:"classification"`
	ScoringComplete       bool           `gorm:"index" json:"scoringComplete"`
	ScoringSource         string         `gorm:"type:text" json:"-"`
	SourceSheet           string         `json:"sourceSheet"`
	SourceRow             int            `json:"sourceRow"`
	CreatedAt             time.Time      `json:"createdAt"`
	UpdatedAt             time.Time      `json:"updatedAt"`
	DeletedAt             gorm.DeletedAt `gorm:"index" json:"-"`
}
type employeeInput struct {
	No                    int            `json:"no"`
	Name                  string         `json:"name"`
	NIP                   string         `json:"nip"`
	Position              string         `json:"position"`
	Education             string         `json:"education"`
	AssessmentHistory     string         `json:"assessmentHistory"`
	AssessmentAttended    *bool          `json:"assessmentAttended"`
	AssessmentDate        string         `json:"assessmentDate"`
	Assessment            string         `json:"assessment"`
	LearningCount         any            `json:"learningCount"`
	LearningEligibleCount any            `json:"learningEligibleCount"`
	RoleRangeCount        any            `json:"roleRangeCount"`
	ProfessionCount       any            `json:"professionCount"`
	PerformanceSource     string         `json:"performanceSource"`
	PerformanceRatings    []string       `json:"performanceRatings"`
	Certifications        string         `json:"certifications"`
	CertificationItems    []string       `json:"certificationItems"`
	CertStatus            string         `json:"certStatus"`
	CertCount             any            `json:"certCount"`
	CertEligibleCount     any            `json:"certEligibleCount"`
	Note                  string         `json:"note"`
	Indicators            map[string]any `json:"indicators"`
}

func applyEmployeeInput(e *Employee, in employeeInput) {
	indicators := normalizeIndicators(in.Indicators)
	e.No = in.No
	e.Name = in.Name
	e.NIP = in.NIP
	e.Position = in.Position
	e.Education = in.Education
	if in.AssessmentAttended != nil {
		attended := *in.AssessmentAttended
		e.AssessmentAttended = &attended
		if *in.AssessmentAttended {
			e.AssessmentDate = in.AssessmentDate
			e.AssessmentHistory = "Pernah Ikut"
			if parsed, err := time.Parse("2006-01-02", in.AssessmentDate); err == nil {
				e.AssessmentHistory += ", " + formatIndonesianDate(parsed)
			}
		} else {
			e.AssessmentDate = ""
			e.AssessmentHistory = "Belum Pernah Ikut"
		}
	} else {
		e.AssessmentHistory = in.AssessmentHistory
		if in.AssessmentHistory == "" {
			e.AssessmentAttended = nil
			e.AssessmentDate = ""
		} else {
			attended, date := assessmentHistoryFields(in.AssessmentHistory)
			e.AssessmentAttended = &attended
			e.AssessmentDate = date
		}
	}
	e.Assessment = in.Assessment
	e.LearningCount = numberOrString(in.LearningCount)
	e.LearningEligibleCount = numberOrString(in.LearningEligibleCount)
	e.RoleRangeCount = numberOrString(in.RoleRangeCount)
	e.ProfessionCount = numberOrString(in.ProfessionCount)
	e.PerformanceSource = in.PerformanceSource
	if in.PerformanceRatings != nil {
		ratings := normalizePerformanceRatings(in.PerformanceRatings)
		e.PerformanceRatings = mustJSON(ratings)
		e.PerformanceSource = strings.Join(ratings, ",")
		if value, ok := performanceScore(ratings); ok {
			indicators["performance"] = value
		} else {
			indicators["performance"] = nil
		}
	} else if in.PerformanceSource != "" {
		ratings := parsePerformanceRatings(in.PerformanceSource)
		e.PerformanceRatings = mustJSON(ratings)
		if value, ok := performanceScore(ratings); ok {
			indicators["performance"] = value
		}
	}
	e.Certifications = in.Certifications
	if in.CertificationItems != nil {
		items := cleanCertificationItems(in.CertificationItems)
		e.CertificationItems = mustJSON(items)
		e.Certifications = formatCertificationItems(items)
		in.CertCount = len(items)
	} else {
		items := parseCertificationItems(in.Certifications)
		e.CertificationItems = mustJSON(items)
		e.Certifications = formatCertificationItems(items)
		in.CertCount = len(items)
	}
	e.CertStatus = in.CertStatus
	e.CertCount = numberOrString(in.CertCount)
	e.CertEligibleCount = numberOrString(in.CertEligibleCount)
	e.Note = in.Note
	b, _ := json.Marshal(indicators)
	e.Indicators = string(b)
}

func normalizePerformanceRatings(ratings []string) []string {
	out := make([]string, 2)
	for i := 0; i < len(ratings) && i < len(out); i++ {
		rating := strings.ToUpper(strings.TrimSpace(ratings[i]))
		if rating == "A" || rating == "B" || rating == "C" || rating == "D" {
			out[i] = rating
		}
	}
	return out
}

func parsePerformanceRatings(value string) []string {
	return normalizePerformanceRatings(strings.Split(value, ","))
}

func performanceScore(ratings []string) (float64, bool) {
	scores := map[string]float64{"A": 150, "B": 125, "C": 100, "D": 85}
	total, count := 0.0, 0
	for _, rating := range normalizePerformanceRatings(ratings) {
		if score, ok := scores[rating]; ok {
			total += score
			count++
		}
	}
	if count == 0 {
		return 0, false
	}
	return total / float64(count), true
}

func validateStructuredEmployeeInput(in employeeInput) error {
	if in.AssessmentAttended == nil && strings.TrimSpace(in.AssessmentHistory) == "" {
		return fmt.Errorf("Status riwayat asesmen wajib dipilih")
	}
	if in.AssessmentAttended != nil && *in.AssessmentAttended {
		if _, err := time.Parse("2006-01-02", in.AssessmentDate); err != nil {
			return fmt.Errorf("Tanggal asesmen wajib diisi dengan tanggal yang valid")
		}
	}
	if in.PerformanceRatings != nil {
		if len(in.PerformanceRatings) != 2 {
			return fmt.Errorf("Nilai kinerja harus memuat dua semester")
		}
		for _, rating := range in.PerformanceRatings {
			rating = strings.ToUpper(strings.TrimSpace(rating))
			if rating != "" && rating != "A" && rating != "B" && rating != "C" && rating != "D" {
				return fmt.Errorf("Predikat kinerja hanya dapat berupa A, B, C, D, atau kosong")
			}
		}
	}
	return nil
}

var certificationNumberPrefix = regexp.MustCompile(`^\s*\d+\s*[.)-]\s*`)

func cleanCertificationItems(items []string) []string {
	clean := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(certificationNumberPrefix.ReplaceAllString(item, ""))
		if item != "" && item != "-" {
			clean = append(clean, item)
		}
	}
	return clean
}

func formatCertificationItems(items []string) string {
	lines := make([]string, len(items))
	for i, item := range items {
		lines[i] = fmt.Sprintf("%d. %s", i+1, strings.TrimSpace(item))
	}
	if len(lines) == 0 {
		return "-"
	}
	return strings.Join(lines, "\n")
}

func parseCertificationItems(value string) []string {
	lines := strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
	items := []string{}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || line == "-" {
			continue
		}
		if certificationNumberPrefix.MatchString(line) {
			items = append(items, strings.TrimSpace(certificationNumberPrefix.ReplaceAllString(line, "")))
			continue
		}
		if len(items) == 0 {
			items = append(items, line)
		} else {
			items[len(items)-1] += " " + line
		}
	}
	return items
}

func assessmentHistoryFields(value string) (bool, string) {
	text := strings.TrimSpace(value)
	lower := strings.ToLower(text)
	attended := strings.Contains(lower, "pernah ikut") && !strings.Contains(lower, "belum pernah")
	if !attended {
		return false, ""
	}
	parts := strings.SplitN(text, ",", 2)
	if len(parts) < 2 {
		return true, ""
	}
	dateParts := strings.Fields(strings.TrimSpace(parts[1]))
	if len(dateParts) != 3 {
		return true, ""
	}
	day, err := strconv.Atoi(strings.TrimSuffix(dateParts[0], "."))
	year, yearErr := strconv.Atoi(dateParts[2])
	months := map[string]time.Month{"jan": time.January, "januari": time.January, "feb": time.February, "februari": time.February, "mar": time.March, "maret": time.March, "apr": time.April, "april": time.April, "mei": time.May, "may": time.May, "jun": time.June, "juni": time.June, "jul": time.July, "juli": time.July, "agu": time.August, "ags": time.August, "ags.": time.August, "agustus": time.August, "sep": time.September, "sept": time.September, "september": time.September, "okt": time.October, "oktober": time.October, "nov": time.November, "november": time.November, "des": time.December, "desember": time.December}
	month, ok := months[strings.ToLower(strings.TrimSuffix(dateParts[1], "."))]
	if err != nil || yearErr != nil || !ok || day < 1 || day > 31 {
		return true, ""
	}
	parsed := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	if parsed.Day() != day || parsed.Month() != month || parsed.Year() != year {
		return true, ""
	}
	return true, parsed.Format("2006-01-02")
}

func formatIndonesianDate(date time.Time) string {
	months := [...]string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	return fmt.Sprintf("%d %s %d", date.Day(), months[int(date.Month())-1], date.Year())
}

func normalizeIndicators(source map[string]any) map[string]any {
	out := make(map[string]any, len(source))
	for key, value := range source {
		if text, ok := value.(string); ok {
			text = strings.TrimSpace(text)
			if text == "" {
				out[key] = nil
				continue
			}
			if n, err := strconv.ParseFloat(text, 64); err == nil {
				out[key] = n
				continue
			}
		}
		out[key] = value
	}
	return out
}

type RawRecord struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	NIP       string    `gorm:"index" json:"nip"`
	Name      string    `json:"name"`
	Data      string    `gorm:"type:text" json:"-"`
	Draft     bool      `gorm:"index" json:"draft"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
type AuditLog struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Entity    string    `json:"entity"`
	EntityID  string    `json:"entityId"`
	Before    string    `gorm:"type:text" json:"before"`
	After     string    `gorm:"type:text" json:"after"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"createdAt"`
}
type ImportJob struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	FileName  string    `json:"fileName"`
	Status    string    `json:"status"`
	Summary   string    `gorm:"type:text" json:"summary"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
type ImportJobRow struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	ImportJobID      uint      `gorm:"index" json:"importJobId"`
	RowNumber        int       `json:"rowNumber"`
	Data             string    `gorm:"type:text" json:"data"`
	ValidationStatus string    `json:"validationStatus"`
	Error            string    `json:"error"`
	CreatedAt        time.Time `json:"createdAt"`
}
type Finding struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	NIP          string    `gorm:"index" json:"nip"`
	SourceSheet  string    `json:"sourceSheet"`
	Field        string    `json:"field"`
	SourceValue  string    `json:"sourceValue"`
	CompareValue string    `json:"compareValue"`
	Kind         string    `json:"kind"`
	Severity     string    `gorm:"index" json:"severity"`
	Blocking     bool      `gorm:"index" json:"blocking"`
	Status       string    `gorm:"default:open" json:"status"`
	Note         string    `json:"note"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}
type ValidationRun struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Actor     string    `json:"actor"`
	Summary   string    `gorm:"type:text" json:"summary"`
	CreatedAt time.Time `json:"createdAt"`
}
type ScoringSnapshot struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	EmployeeID      uint      `gorm:"index" json:"employeeId"`
	NIP             string    `gorm:"index" json:"nip"`
	CriteriaVersion int       `json:"criteriaVersion"`
	K               float64   `json:"K"`
	S               float64   `json:"S"`
	A               float64   `json:"A"`
	Final           float64   `json:"final"`
	Classification  string    `json:"classification"`
	Inputs          string    `gorm:"type:text" json:"inputs"`
	CreatedAt       time.Time `json:"createdAt"`
}

// AssessmentPeriod identifies one formal semiannual KSA cycle. PeriodAssessments
// are immutable within a period key except when that same period is re-imported.
type AssessmentPeriod struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	Key             string    `gorm:"uniqueIndex" json:"key"`
	Year            int       `gorm:"index" json:"year"`
	Semester        int       `json:"semester"`
	Label           string    `json:"label"`
	Status          string    `json:"status"`
	SourceFile      string    `json:"sourceFile"`
	CriteriaVersion int       `json:"criteriaVersion"`
	CreatedBy       string    `json:"createdBy"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}
type PeriodAssessment struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	PeriodID         uint      `gorm:"uniqueIndex:idx_period_employee" json:"periodId"`
	EmployeeID       uint      `gorm:"uniqueIndex:idx_period_employee;index" json:"employeeId"`
	NIP              string    `gorm:"index" json:"nip"`
	Name             string    `json:"name"`
	CriteriaVersion  int       `json:"criteriaVersion"`
	K                float64   `json:"K"`
	S                float64   `json:"S"`
	A                float64   `json:"A"`
	Final            float64   `json:"final"`
	Classification   string    `json:"classification"`
	ScoringComplete  bool      `json:"scoringComplete"`
	Assessment       string    `json:"assessment"`
	PerformanceRates string    `gorm:"type:text" json:"performanceRatings"`
	Indicators       string    `gorm:"type:text" json:"-"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}
type SyncEvent struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	Provider      string    `json:"provider"`
	Operation     string    `json:"operation"`
	Status        string    `json:"status"`
	SpreadsheetID string    `json:"spreadsheetId"`
	SheetRange    string    `json:"range"`
	Rows          int       `json:"rows"`
	Message       string    `json:"message"`
	Actor         string    `json:"actor"`
	CreatedAt     time.Time `json:"createdAt"`
}
type Criteria struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Version   int       `gorm:"uniqueIndex" json:"version"`
	Config    string    `gorm:"type:text" json:"config"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"createdAt"`
	CreatedBy string    `json:"createdBy"`
}
type rateWindow struct {
	count   int
	expires time.Time
}
type App struct {
	db     *gorm.DB
	secret []byte
	source map[string]any
	rateMu sync.Mutex
	rates  map[string]rateWindow
}

const databaseBackupFormat = "ksa-database-backup"
const databaseBackupVersion = 1
const maxDatabaseBackupSize = 256 << 20
const maxDatabaseBackupRows = 1_000_000

type backupArchive struct {
	Format    string                      `json:"format"`
	Version   int                         `json:"version"`
	CreatedAt time.Time                   `json:"createdAt"`
	Driver    string                      `json:"driver"`
	Counts    map[string]int              `json:"counts"`
	Tables    map[string][]map[string]any `json:"tables"`
}

func databaseTableNames(db *gorm.DB) ([]string, error) {
	tables, err := db.Migrator().GetTables()
	if err != nil {
		return nil, err
	}
	appTables := tables[:0]
	for _, table := range tables {
		if !strings.HasPrefix(strings.ToLower(table), "sqlite_") {
			appTables = append(appTables, table)
		}
	}
	sort.Strings(appTables)
	return appTables, nil
}

func backupCell(value any) any {
	switch typed := value.(type) {
	case []byte:
		return string(typed)
	case time.Time:
		return typed.Format(time.RFC3339Nano)
	default:
		return value
	}
}

func validateBackupArchive(db *gorm.DB, archive backupArchive) error {
	if archive.Format != databaseBackupFormat || archive.Version != databaseBackupVersion || archive.CreatedAt.IsZero() {
		return errors.New("format atau versi cadangan tidak didukung")
	}
	tables, err := databaseTableNames(db)
	if err != nil {
		return fmt.Errorf("gagal memeriksa struktur database: %w", err)
	}
	if len(archive.Tables) != len(tables) || len(archive.Counts) != len(tables) {
		return errors.New("struktur tabel cadangan tidak sesuai dengan aplikasi")
	}
	totalRows := 0
	for _, table := range tables {
		rows, exists := archive.Tables[table]
		if !exists || archive.Counts[table] != len(rows) {
			return fmt.Errorf("data tabel %q tidak lengkap atau jumlah record tidak sesuai", table)
		}
		totalRows += len(rows)
		if totalRows > maxDatabaseBackupRows {
			return errors.New("cadangan melebihi batas jumlah record")
		}
		columnTypes, err := db.Migrator().ColumnTypes(table)
		if err != nil {
			return fmt.Errorf("gagal memeriksa kolom tabel %q: %w", table, err)
		}
		columns := make(map[string]bool, len(columnTypes))
		for _, column := range columnTypes {
			columns[strings.ToLower(column.Name())] = true
		}
		for _, row := range rows {
			if row == nil {
				return fmt.Errorf("tabel %q berisi record kosong", table)
			}
			for column := range row {
				if !columns[strings.ToLower(column)] {
					return fmt.Errorf("kolom %q tidak dikenal pada tabel %q", column, table)
				}
			}
		}
	}
	return nil
}

type employeeSeed struct {
	ID                    string         `json:"id"`
	No                    int            `json:"no"`
	Name                  string         `json:"name"`
	NIP                   *string        `json:"nip"`
	Position              string         `json:"position"`
	Education             string         `json:"education"`
	AssessmentHistory     string         `json:"assessmentHistory"`
	Assessment            string         `json:"assessment"`
	LearningCount         any            `json:"learningCount"`
	LearningEligibleCount any            `json:"learningEligibleCount"`
	RoleRangeCount        any            `json:"roleRangeCount"`
	ProfessionCount       any            `json:"professionCount"`
	PerformanceSource     string         `json:"performanceSource"`
	Certifications        string         `json:"certifications"`
	CertStatus            string         `json:"certStatus"`
	CertCount             any            `json:"certCount"`
	CertEligibleCount     any            `json:"certEligibleCount"`
	Note                  string         `json:"note"`
	Indicators            map[string]any `json:"indicators"`
	Scoring               map[string]any `json:"scoring"`
	Source                struct {
		Sheet string `json:"sheet"`
		Row   int    `json:"row"`
	} `json:"source"`
}

func main() {
	dsn := os.Getenv("DATABASE_URL")
	driver := strings.ToLower(os.Getenv("DATABASE_DRIVER"))
	var db *gorm.DB
	var err error
	if driver == "sqlite" || strings.HasPrefix(dsn, "sqlite:") {
		path := env("SQLITE_PATH", "./data/ksa.db")
		if strings.HasPrefix(dsn, "sqlite:") {
			path = strings.TrimPrefix(dsn, "sqlite:")
		}
		_ = os.MkdirAll(filepath.Dir(path), 0755)
		db, err = gorm.Open(sqlite.Open(path), &gorm.Config{})
	} else {
		if dsn == "" {
			log.Fatal("DATABASE_URL is required for PostgreSQL")
		}
		db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{})
	}
	if err != nil {
		log.Fatal(err)
	}
	if err = db.AutoMigrate(&User{}, &Role{}, &Permission{}, &Employee{}, &RawRecord{}, &AuditLog{}, &ImportJob{}, &ImportJobRow{}, &Finding{}, &ValidationRun{}, &Criteria{}, &ScoringSnapshot{}, &AssessmentPeriod{}, &PeriodAssessment{}, &SyncEvent{}); err != nil {
		log.Fatal(err)
	}
	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		log.Fatal("JWT_SECRET must be set to at least 32 characters")
	}
	app := &App{db: db, secret: []byte(secret), source: map[string]any{}}
	app.seed(os.Getenv("SEED_FILE"), os.Getenv("ADMIN_USERNAME"), os.Getenv("ADMIN_PASSWORD"))
	mux := http.NewServeMux()
	mux.HandleFunc("/health", app.health)
	mux.Handle("/api/v1/auth/login", app.loginLimit(http.HandlerFunc(app.login)))
	mux.HandleFunc("/api/v1/auth/me", app.auth(app.me))
	mux.HandleFunc("/api/v1/auth/logout", app.auth(app.logout))
	mux.HandleFunc("/api/v1/", app.auth(app.routes))
	addr := env("API_ADDR", ":8080")
	log.Printf("KSA API listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, app.cors(mux)))
}
func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func (a *App) seed(path, user, pass string) {
	if path != "" {
		b, e := os.ReadFile(path)
		if e == nil {
			var payload struct {
				Employees  []employeeSeed   `json:"employees"`
				Raw        []map[string]any `json:"raw"`
				Comparison []map[string]any `json:"comparison"`
				Source     map[string]any   `json:"source"`
			}
			if json.Unmarshal(b, &payload) == nil {
				a.source = map[string]any{"metadata": payload.Source, "raw": payload.Raw, "comparison": payload.Comparison}
				for _, s := range payload.Employees {
					nip := ""
					if s.NIP != nil {
						nip = *s.NIP
					}
					attended, assessmentDate := assessmentHistoryFields(s.AssessmentHistory)
					ib, _ := json.Marshal(s.Indicators)
					sourceScoring, _ := json.Marshal(s.Scoring)
					calculated := score(s.Indicators)
					complete := calculated["complete"] == true
					emp := Employee{SourceID: s.ID, No: s.No, Name: s.Name, NIP: nip, Position: s.Position, Education: s.Education, AssessmentHistory: s.AssessmentHistory, AssessmentAttended: &attended, AssessmentDate: assessmentDate, Assessment: s.Assessment, LearningCount: s.LearningCount, LearningEligibleCount: s.LearningEligibleCount, RoleRangeCount: s.RoleRangeCount, ProfessionCount: s.ProfessionCount, PerformanceSource: s.PerformanceSource, PerformanceRatings: mustJSON(parsePerformanceRatings(s.PerformanceSource)), Certifications: formatCertificationItems(parseCertificationItems(s.Certifications)), CertificationItems: mustJSON(parseCertificationItems(s.Certifications)), CertStatus: s.CertStatus, CertCount: len(parseCertificationItems(s.Certifications)), CertEligibleCount: s.CertEligibleCount, Note: s.Note, Indicators: string(ib), K: num(calculated["K"]), S: num(calculated["S"]), A: num(calculated["A"]), Final: num(calculated["final"]), Classification: str(calculated["classification"]), ScoringComplete: complete, ScoringSource: string(sourceScoring), SourceSheet: s.Source.Sheet, SourceRow: s.Source.Row}
					a.db.Where("source_id = ?", emp.SourceID).FirstOrCreate(&emp)
				}
				var rawCount int64
				a.db.Model(&RawRecord{}).Count(&rawCount)
				if rawCount == 0 {
					for _, rr := range payload.Raw {
						vals, _ := rr["values"].([]any)
						if len(vals) < 11 {
							continue
						}
						record := map[string]any{"no": vals[0], "name": vals[1], "nip": vals[2], "position": vals[3], "education": vals[4], "assessmentHistory": vals[5], "assessment": vals[6], "learningCount": vals[7], "roleRangeCount": vals[8], "professionCount": vals[9], "performanceSource": vals[10]}
						a.db.Create(&RawRecord{NIP: fmt.Sprint(vals[2]), Name: fmt.Sprint(vals[1]), Data: mustJSON(record)})
					}
				}
			}
		}
	}
	if user == "" {
		user = "admin"
	}
	if pass == "" {
		log.Fatal("ADMIN_PASSWORD must be set before first start")
	}
	if len(pass) < 12 {
		log.Fatal("ADMIN_PASSWORD must contain at least 12 characters")
	}
	for _, role := range []Role{{Name: "administrator", Description: "Akses penuh dan konfigurasi"}, {Name: "hr_manager", Description: "Kelola data, impor, dan validasi"}, {Name: "viewer", Description: "Akses baca"}} {
		a.db.Where("name = ?", role.Name).FirstOrCreate(&role)
	}
	for _, permission := range []Permission{{Code: "employees.read", Description: "Baca data pegawai"}, {Code: "employees.write", Description: "Kelola data pegawai"}, {Code: "imports.manage", Description: "Kelola impor"}, {Code: "users.manage", Description: "Kelola pengguna"}, {Code: "criteria.manage", Description: "Kelola kriteria scoring"}} {
		a.db.Where("code = ?", permission.Code).FirstOrCreate(&permission)
	}
	var u User
	if a.db.Where("username = ?", user).First(&u).Error == gorm.ErrRecordNotFound {
		h, _ := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
		a.db.Create(&User{Username: user, PasswordHash: string(h), Role: "administrator"})
	}
	var c Criteria
	if a.db.Where("active = ?", true).First(&c).Error == gorm.ErrRecordNotFound {
		criteriaSource := any(nil)
		if metadata, ok := a.source["metadata"].(map[string]any); ok {
			criteriaSource = metadata["criteria"]
		}
		cfg, _ := json.Marshal(map[string]any{"weights": map[string]float64{"K": .4, "S": .4, "A": .2}, "thresholds": map[string]int{"I": 85, "II": 65}, "source": "DATABASE KSA.xlsx", "sourceCriteria": criteriaSource})
		a.db.Create(&Criteria{Version: 1, Config: string(cfg), Active: true, CreatedBy: "seed"})
	}
	var activeCriteria Criteria
	a.db.Where("active = ?", true).First(&activeCriteria)
	var seededEmployees []Employee
	a.db.Find(&seededEmployees)
	for _, employee := range seededEmployees {
		var count int64
		a.db.Model(&ScoringSnapshot{}).Where("employee_id = ?", employee.ID).Count(&count)
		if count == 0 && employee.ScoringComplete {
			a.db.Create(&ScoringSnapshot{EmployeeID: employee.ID, NIP: employee.NIP, CriteriaVersion: activeCriteria.Version, K: employee.K, S: employee.S, A: employee.A, Final: employee.Final, Classification: employee.Classification, Inputs: employee.Indicators})
		}
	}
}
func num(v any) float64 {
	n, _ := excelNumber(v)
	if n != 0 {
		return n
	}
	if text, ok := v.(string); ok {
		n, _ = strconv.ParseFloat(strings.TrimSpace(text), 64)
	}
	return n
}
func numberOrString(value any) any {
	if text, ok := value.(string); ok {
		text = strings.TrimSpace(text)
		if text == "" {
			return nil
		}
		if n, err := strconv.ParseFloat(text, 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
			return n
		}
		return text
	}
	return value
}
func str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
func (a *App) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := env("CORS_ORIGIN", "http://localhost:5173")
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if r.Method == "OPTIONS" {
			w.WriteHeader(204)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (a *App) health(w http.ResponseWriter, r *http.Request) {
	write(w, 200, map[string]any{"status": "ok"})
}
func (a *App) loginLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.RemoteAddr
		if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			host = h
		}
		now := time.Now()
		a.rateMu.Lock()
		if a.rates == nil {
			a.rates = map[string]rateWindow{}
		}
		window := a.rates[host]
		if now.After(window.expires) {
			window = rateWindow{expires: now.Add(5 * time.Minute)}
		}
		if window.count >= 10 {
			a.rateMu.Unlock()
			write(w, http.StatusTooManyRequests, map[string]string{"error": "Terlalu banyak percobaan login. Coba lagi beberapa menit."})
			return
		}
		window.count++
		a.rates[host] = window
		a.rateMu.Unlock()
		next.ServeHTTP(w, r)
	})
}
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		write(w, 405, nil)
		return
	}
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in) != nil {
		write(w, 400, map[string]string{"error": "JSON tidak valid"})
		return
	}
	var u User
	if a.db.Where("username = ?", in.Username).First(&u).Error != nil || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Password)) != nil {
		write(w, 401, map[string]string{"error": "Kredensial tidak sesuai"})
		return
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": strconv.Itoa(int(u.ID)), "username": u.Username, "role": u.Role, "exp": time.Now().Add(12 * time.Hour).Unix()})
	ss, _ := token.SignedString(a.secret)
	a.db.Create(&AuditLog{Actor: u.Username, Action: "login", Entity: "session", EntityID: strconv.Itoa(int(u.ID)), Reason: "Login berhasil"})
	write(w, 200, map[string]any{"token": ss, "user": u})
}

type ctxKey int

const userKey ctxKey = 1

func (a *App) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		t, e := jwt.Parse(h, func(t *jwt.Token) (any, error) {
			if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
				return nil, errors.New("invalid method")
			}
			return a.secret, nil
		})
		if e != nil || !t.Valid {
			write(w, 401, map[string]string{"error": "Autentikasi diperlukan"})
			return
		}
		cl, ok := t.Claims.(jwt.MapClaims)
		if !ok {
			write(w, 401, nil)
			return
		}
		var u User
		if a.db.First(&u, cl["sub"]).Error != nil {
			write(w, 401, nil)
			return
		}
		next(w, r.WithContext(contextWith(r, u)))
	}
}
func contextWith(r *http.Request, u User) context.Context {
	return context.WithValue(r.Context(), userKey, u)
}
func current(r *http.Request) User { u, _ := r.Context().Value(userKey).(User); return u }
func (a *App) me(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		write(w, 200, current(r))
		return
	}
	if r.Method != http.MethodPatch {
		write(w, 405, nil)
		return
	}
	var in struct {
		Username        string `json:"username"`
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in) != nil {
		write(w, 400, map[string]string{"error": "Data akun tidak valid"})
		return
	}
	u := current(r)
	var stored User
	if a.db.First(&stored, u.ID).Error != nil {
		write(w, 404, nil)
		return
	}
	name := strings.TrimSpace(in.Username)
	if len(name) < 3 || len(name) > 100 {
		write(w, 400, map[string]string{"error": "Nama pengguna harus 3–100 karakter"})
		return
	}
	if in.NewPassword != "" {
		if len(in.NewPassword) < 12 || len(in.NewPassword) > 72 {
			write(w, 400, map[string]string{"error": "Kata sandi baru wajib 12–72 byte"})
			return
		}
		if bcrypt.CompareHashAndPassword([]byte(stored.PasswordHash), []byte(in.CurrentPassword)) != nil {
			write(w, 403, map[string]string{"error": "Kata sandi saat ini tidak sesuai"})
			return
		}
	}
	before := mustJSON(map[string]any{"id": stored.ID, "username": stored.Username})
	stored.Username = name
	if in.NewPassword != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(in.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			write(w, 500, nil)
			return
		}
		stored.PasswordHash = string(hash)
	}
	if err := a.db.Save(&stored).Error; err != nil {
		write(w, 409, map[string]string{"error": "Nama pengguna sudah digunakan"})
		return
	}
	a.audit(r, "account_update", "user", strconv.Itoa(int(stored.ID)), before, mustJSON(map[string]any{"id": stored.ID, "username": stored.Username}), "Pembaruan profil dan keamanan akun")
	write(w, 200, map[string]any{"id": stored.ID, "username": stored.Username, "role": stored.Role, "createdAt": stored.CreatedAt})
}
func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	u := current(r)
	a.db.Create(&AuditLog{Actor: u.Username, Action: "logout", Entity: "session", EntityID: strconv.Itoa(int(u.ID)), Reason: "Logout"})
	write(w, 200, map[string]bool{"ok": true})
}
func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}
func (a *App) createDatabaseBackup(w http.ResponseWriter, r *http.Request) {
	if current(r).Role != "administrator" {
		write(w, http.StatusForbidden, map[string]string{"error": "Hanya administrator yang dapat membuat cadangan database"})
		return
	}
	if r.Method != http.MethodGet {
		write(w, http.StatusMethodNotAllowed, nil)
		return
	}
	archive := backupArchive{
		Format:    databaseBackupFormat,
		Version:   databaseBackupVersion,
		CreatedAt: time.Now().UTC(),
		Driver:    a.db.Dialector.Name(),
		Counts:    map[string]int{},
		Tables:    map[string][]map[string]any{},
	}
	err := a.db.Transaction(func(tx *gorm.DB) error {
		tables, err := databaseTableNames(tx)
		if err != nil {
			return err
		}
		for _, table := range tables {
			rows := make([]map[string]any, 0)
			if err := tx.Table(table).Order("id ASC").Find(&rows).Error; err != nil {
				return fmt.Errorf("gagal membaca tabel %q: %w", table, err)
			}
			for _, row := range rows {
				for column, value := range row {
					row[column] = backupCell(value)
				}
			}
			archive.Counts[table] = len(rows)
			archive.Tables[table] = rows
		}
		return nil
	})
	if err != nil {
		log.Printf("database backup failed: %v", err)
		write(w, http.StatusInternalServerError, map[string]string{"error": "Cadangan database gagal dibuat: " + err.Error()})
		return
	}
	if err := validateBackupArchive(a.db, archive); err != nil {
		log.Printf("database backup validation failed: %v", err)
		write(w, http.StatusInternalServerError, map[string]string{"error": "Cadangan database tidak lengkap atau tidak dapat dipulihkan: " + err.Error()})
		return
	}
	body, err := json.MarshalIndent(archive, "", "  ")
	if err != nil {
		write(w, http.StatusInternalServerError, map[string]string{"error": "Cadangan database gagal disusun"})
		return
	}
	if len(body) > maxDatabaseBackupSize {
		write(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "Cadangan melebihi batas ukuran pemulihan 256 MB"})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="cadangan-database-ksa-%s.json"`, archive.CreatedAt.Format("20060102-150405")))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (a *App) restoreDatabase(w http.ResponseWriter, r *http.Request) {
	if current(r).Role != "administrator" {
		write(w, http.StatusForbidden, map[string]string{"error": "Hanya administrator yang dapat memulihkan database"})
		return
	}
	if r.Method != http.MethodPost {
		write(w, http.StatusMethodNotAllowed, nil)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxDatabaseBackupSize)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var archive backupArchive
	if err := decoder.Decode(&archive); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			write(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "File cadangan melebihi batas ukuran 256 MB"})
			return
		}
		write(w, http.StatusBadRequest, map[string]string{"error": "File cadangan tidak valid atau melebihi batas ukuran"})
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		write(w, http.StatusBadRequest, map[string]string{"error": "File cadangan berisi data tambahan yang tidak valid"})
		return
	}
	if err := validateBackupArchive(a.db, archive); err != nil {
		write(w, http.StatusBadRequest, map[string]string{"error": "Cadangan tidak dapat dipulihkan: " + err.Error()})
		return
	}
	err := a.db.Transaction(func(tx *gorm.DB) error {
		tables, err := databaseTableNames(tx)
		if err != nil {
			return err
		}
		for _, table := range tables {
			quoted := `"` + strings.ReplaceAll(table, `"`, `""`) + `"`
			if err := tx.Exec("DELETE FROM " + quoted).Error; err != nil {
				return fmt.Errorf("gagal mengosongkan tabel %q: %w", table, err)
			}
		}
		for _, table := range tables {
			for _, row := range archive.Tables[table] {
				if err := tx.Table(table).Create(&row).Error; err != nil {
					return fmt.Errorf("gagal memulihkan tabel %q: %w", table, err)
				}
			}
		}
		if tx.Dialector.Name() == "postgres" {
			for _, table := range tables {
				columnTypes, err := tx.Migrator().ColumnTypes(table)
				if err != nil {
					return err
				}
				hasID := false
				for _, column := range columnTypes {
					if strings.EqualFold(column.Name(), "id") {
						hasID = true
						break
					}
				}
				if hasID {
					quoted := `"` + strings.ReplaceAll(table, `"`, `""`) + `"`
					query := `SELECT setval(pg_get_serial_sequence(?, 'id'), COALESCE(MAX(id), 1), MAX(id) IS NOT NULL) FROM ` + quoted
					if err := tx.Exec(query, table).Error; err != nil {
						return fmt.Errorf("gagal menyelaraskan urutan ID tabel %q: %w", table, err)
					}
				}
			}
		}
		user := current(r)
		return tx.Create(&AuditLog{
			Actor:  user.Username,
			Action: "database_restore",
			Entity: "database",
			Reason: "Database dipulihkan dari cadangan",
		}).Error
	})
	if err != nil {
		log.Printf("database restore failed: %v", err)
		write(w, http.StatusInternalServerError, map[string]string{"error": "Pemulihan gagal dan seluruh perubahan dibatalkan: " + err.Error()})
		return
	}
	write(w, http.StatusOK, map[string]any{"restoredAt": time.Now().UTC(), "counts": archive.Counts})
}

func (a *App) routes(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/api/v1/")
	switch {
	case p == "data/backup" && r.Method == http.MethodGet:
		a.createDatabaseBackup(w, r)
	case p == "data/restore" && r.Method == http.MethodPost:
		a.restoreDatabase(w, r)
	case p == "dashboard/overview" && r.Method == "GET":
		a.overview(w, r)
	case p == "dashboard/classification" && r.Method == "GET":
		a.classification(w, r)
	case p == "dashboard/indicators" && r.Method == "GET":
		a.indicators(w, r)
	case p == "dashboard/assessment-results" && r.Method == "GET":
		a.assessmentResults(w, r)
	case p == "data-quality/summary" && r.Method == "GET":
		a.dataQualitySummary(w, r)
	case p == "assessment-periods" && r.Method == "GET":
		a.assessmentPeriods(w, r, "")
	case strings.HasPrefix(p, "assessment-periods/") && r.Method == "GET":
		a.assessmentPeriods(w, r, strings.TrimPrefix(p, "assessment-periods/"))
	case p == "talent/classification" && r.Method == "GET":
		a.classification(w, r)
	case p == "talent/employees" && r.Method == "GET":
		a.listEmployees(w, r)
	case p == "employees" && r.Method == "GET":
		a.listEmployees(w, r)
	case p == "employees" && r.Method == "POST":
		a.createEmployee(w, r)
	case p == "employees/positions" && r.Method == "GET":
		var positions []string
		a.db.Model(&Employee{}).Distinct().Where("trim(position) <> ''").Order("position ASC").Pluck("position", &positions)
		write(w, 200, map[string]any{"data": positions})
	case p == "employees/bulk-delete" && r.Method == "POST":
		a.bulkDeleteEmployees(w, r)
	case p == "employees/export" && r.Method == "GET":
		a.exportEmployees(w, r)
	case strings.HasPrefix(p, "employees/"):
		a.employeeRoute(w, r, strings.TrimPrefix(p, "employees/"))
	case p == "scoring/criteria" && (r.Method == "GET" || r.Method == "POST"):
		a.criteria(w, r)
	case p == "scoring/summary" && r.Method == "GET":
		write(w, 200, map[string]any{"criteria": a.source, "employees": a.listScoring()})
	case p == "scoring/recalculate" && r.Method == "POST":
		a.recalculate(w, r)
	case p == "raw-data" && r.Method == "GET":
		a.rawList(w, r)
	case p == "raw-data" && r.Method == "POST":
		a.rawCreate(w, r)
	case p == "raw-data/publish-batch" && r.Method == "POST":
		a.rawPublishBatch(w, r)
	case strings.HasPrefix(p, "raw-data/"):
		a.rawRoute(w, r, strings.TrimSuffix(strings.TrimPrefix(p, "raw-data/"), "/publish"))
	case p == "import/upload" && r.Method == "POST":
		a.upload(w, r)
	case strings.HasPrefix(p, "import/"):
		a.importRoute(w, r, strings.TrimPrefix(p, "import/"))
	case p == "validation/findings" && r.Method == "GET":
		a.findings(w, r)
	case p == "validation/run" && r.Method == "POST":
		a.runValidation(w, r)
	case strings.HasPrefix(p, "validation/findings/") && r.Method == "PATCH":
		a.updateFinding(w, r, strings.TrimPrefix(p, "validation/findings/"))
	case p == "users" && (r.Method == "GET" || r.Method == "POST"):
		a.users(w, r)
	case p == "auth/password" && r.Method == "POST":
		a.changeOwnPassword(w, r)
	case strings.HasPrefix(p, "users/"):
		a.userRoute(w, r, strings.TrimPrefix(p, "users/"))
	case p == "integrations/google/status" && r.Method == "GET":
		a.googleSyncStatus(w, r)
	case p == "integrations/google/status" && r.Method == "POST":
		a.recordGoogleSync(w, r)
	case p == "integrations/google/employees" && r.Method == "GET":
		a.googleEmployees(w, r)
	case p == "integrations/google/pull" && r.Method == "POST":
		a.googlePull(w, r)
	case p == "audit-logs" && r.Method == "GET":
		var rows []AuditLog
		a.db.Order("id desc").Limit(500).Find(&rows)
		write(w, 200, map[string]any{"data": rows})
	default:
		http.NotFound(w, r)
	}
}
func (a *App) overview(w http.ResponseWriter, r *http.Request) {
	var total int64
	a.db.Model(&Employee{}).Count(&total)
	var rows []Employee
	a.db.Find(&rows)
	counts := map[string]int{"I": 0, "II": 0, "III": 0}
	sum, sumK, sumS, sumA := 0.0, 0.0, 0.0, 0.0
	assessmentResults := map[string]int{"I": 0, "II": 0, "III": 0, "unavailable": 0}
	performanceRatingCounts := []map[string]int{{"A": 0, "B": 0, "C": 0, "D": 0, "blank": 0}, {"A": 0, "B": 0, "C": 0, "D": 0, "blank": 0}}
	indicatorSums := map[string]float64{}
	indicatorCounts := map[string]int{}
	indicatorMaxima := map[string]float64{}
	indicatorKeys := []string{"learningEligible", "roleRange", "professionCount", "assessment", "performance", "certificationEligible", "attendance", "disciplinary"}
	descriptiveValues := map[string][]float64{"final": {}}
	for _, e := range rows {
		if e.ScoringComplete {
			descriptiveValues["final"] = append(descriptiveValues["final"], e.Final)
		}
		if e.ScoringComplete && (e.Classification == "I" || e.Classification == "II" || e.Classification == "III") {
			counts[e.Classification]++
		}
		if e.ScoringComplete {
			sum += e.Final
			sumK += e.K
			sumS += e.S
			sumA += e.A
		}
		if _, ok := assessmentResults[e.Assessment]; ok {
			assessmentResults[e.Assessment]++
		} else {
			assessmentResults["unavailable"]++
		}
		for i, rating := range parsePerformanceRatings(e.PerformanceSource) {
			if rating == "" {
				performanceRatingCounts[i]["blank"]++
			} else {
				performanceRatingCounts[i][rating]++
			}
		}
		var rawIndicators map[string]any
		if json.Unmarshal([]byte(e.Indicators), &rawIndicators) == nil {
			for _, key := range indicatorKeys {
				if value, ok := excelNumber(rawIndicators[key]); ok && value >= 0 && value <= indicatorMaximum(key) {
					indicatorSums[key] += value
					indicatorCounts[key]++
					descriptiveValues[key] = append(descriptiveValues[key], value)
					if value > indicatorMaxima[key] {
						indicatorMaxima[key] = value
					}
				}
			}
		}
	}
	mean := any(nil)
	indicators := map[string]float64{}
	scored := 0
	for _, e := range rows {
		if e.ScoringComplete {
			scored++
		}
	}
	if scored > 0 {
		n := float64(scored)
		mean = sum / n
		indicators = map[string]float64{"K": sumK / n, "S": sumS / n, "A": sumA / n}
	}
	indicatorAverages := map[string]any{}
	descriptives := map[string]any{"final": descriptiveStatistics(descriptiveValues["final"], len(rows))}
	for _, key := range indicatorKeys {
		descriptives[key] = descriptiveStatistics(descriptiveValues[key], len(rows))
		if indicatorCounts[key] == 0 {
			indicatorAverages[key] = map[string]any{"mean": nil, "count": 0}
			continue
		}
		indicatorAverages[key] = map[string]any{"mean": indicatorSums[key] / float64(indicatorCounts[key]), "count": indicatorCounts[key], "max": indicatorMaxima[key]}
	}
	performanceDistribution := []map[string]any{
		{"semester": "Semester 1", "A": performanceRatingCounts[0]["A"], "B": performanceRatingCounts[0]["B"], "C": performanceRatingCounts[0]["C"], "D": performanceRatingCounts[0]["D"], "blank": performanceRatingCounts[0]["blank"]},
		{"semester": "Semester 2", "A": performanceRatingCounts[1]["A"], "B": performanceRatingCounts[1]["B"], "C": performanceRatingCounts[1]["C"], "D": performanceRatingCounts[1]["D"], "blank": performanceRatingCounts[1]["blank"]},
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].UpdatedAt.After(rows[j].UpdatedAt) })
	review := make([]map[string]any, 0, 8)
	for i := 0; i < len(rows) && i < 8; i++ {
		review = append(review, publicEmployee(rows[i]))
	}
	allIndicatorsComplete := 0
	for _, e := range rows {
		values := employeeIndicators(e)
		complete := true
		for _, key := range indicatorKeys {
			if _, ok := excelNumber(values[key]); !ok {
				complete = false
				break
			}
		}
		if complete {
			allIndicatorsComplete++
		}
	}
	var lastUpdated *time.Time
	for _, e := range rows {
		if lastUpdated == nil || e.UpdatedAt.After(*lastUpdated) {
			t := e.UpdatedAt
			lastUpdated = &t
		}
	}
	var periods []AssessmentPeriod
	if a.db.Migrator().HasTable(&AssessmentPeriod{}) {
		a.db.Order("year DESC, semester DESC").Limit(1).Find(&periods)
	}
	var currentPeriod any
	if len(periods) > 0 {
		currentPeriod = periods[0]
	}
	write(w, 200, map[string]any{"totalEmployees": total, "classification": counts, "averageFinalScore": mean, "scoredEmployees": scored, "allIndicatorsComplete": allIndicatorsComplete, "scoreCoverage": map[string]any{"numerator": scored, "denominator": total}, "indicatorCoverageDenominator": total, "indicators": indicators, "indicatorAverages": indicatorAverages, "descriptiveStatistics": descriptives, "assessmentResults": assessmentResults, "performanceDistribution": performanceDistribution, "latestUpdatedAt": lastUpdated, "latestPeriod": currentPeriod, "recentlyUpdated": review})
}

func (a *App) dataQualitySummary(w http.ResponseWriter, r *http.Request) {
	var rows []Employee
	a.db.Find(&rows)
	indicatorKeys := []string{"learningEligible", "roleRange", "professionCount", "assessment", "performance", "certificationEligible", "attendance", "disciplinary"}
	labels := map[string]string{"learningEligible": "Pembelajaran eligible", "roleRange": "Ragam jabatan", "professionCount": "Jumlah unit/profesi", "assessment": "Hasil asesmen", "performance": "Nilai kinerja", "certificationEligible": "Sertifikasi eligible", "attendance": "Absensi", "disciplinary": "Hukuman Disiplin Aktif"}
	indicators := make([]map[string]any, 0, len(indicatorKeys))
	for _, key := range indicatorKeys {
		valid, missing, invalid := 0, 0, 0
		for _, employee := range rows {
			value := employeeIndicators(employee)[key]
			if value == nil || strings.TrimSpace(fmt.Sprint(value)) == "" {
				missing++
				continue
			}
			n, ok := excelNumber(value)
			if !ok || n < 0 || n > indicatorMaximum(key) {
				invalid++
				continue
			}
			valid++
		}
		coverage := 0.0
		if len(rows) > 0 {
			coverage = float64(valid) / float64(len(rows)) * 100
		}
		indicators = append(indicators, map[string]any{"key": key, "label": labels[key], "valid": valid, "missing": missing, "invalid": invalid, "denominator": len(rows), "coveragePercent": coverage, "maximum": indicatorMaximum(key)})
	}
	fields := []struct {
		key, label string
		value      func(Employee) string
	}{
		{"name", "Nama", func(e Employee) string { return e.Name }}, {"nip", "NIP", func(e Employee) string { return e.NIP }}, {"position", "Jabatan", func(e Employee) string { return e.Position }}, {"education", "Pendidikan", func(e Employee) string { return e.Education }}, {"assessment", "Hasil asesmen", func(e Employee) string { return e.Assessment }},
	}
	fieldCompleteness := make([]map[string]any, 0, len(fields))
	for _, field := range fields {
		populated := 0
		for _, employee := range rows {
			if strings.TrimSpace(field.value(employee)) != "" {
				populated++
			}
		}
		fieldCompleteness = append(fieldCompleteness, map[string]any{"key": field.key, "label": field.label, "populated": populated, "missing": len(rows) - populated, "denominator": len(rows)})
	}
	nameCounts := map[string]int{}
	nipCounts := map[string]int{}
	for _, employee := range rows {
		name := strings.ToLower(strings.TrimSpace(employee.Name))
		if name != "" {
			nameCounts[name]++
		}
		if strings.TrimSpace(employee.NIP) != "" {
			nipCounts[employee.NIP]++
		}
	}
	duplicateNames := 0
	for _, count := range nameCounts {
		if count > 1 {
			duplicateNames += count - 1
		}
	}
	duplicateNIPs := 0
	for _, count := range nipCounts {
		if count > 1 {
			duplicateNIPs += count - 1
		}
	}
	var openFindings int64
	a.db.Model(&Finding{}).Where("status = ?", "open").Count(&openFindings)
	activeCriteria := Criteria{}
	a.db.Where("active = ?", true).First(&activeCriteria)
	weights, thresholds := criteriaParameters(activeCriteria)
	formulaMismatches := 0
	for _, employee := range rows {
		result := scoreWithCriteria(employeeIndicators(employee), weights, thresholds)
		if result["complete"] != employee.ScoringComplete {
			formulaMismatches++
			continue
		}
		if result["complete"] == true && (math.Abs(num(result["K"])-employee.K) > 1e-8 || math.Abs(num(result["S"])-employee.S) > 1e-8 || math.Abs(num(result["A"])-employee.A) > 1e-8 || math.Abs(num(result["final"])-employee.Final) > 1e-8 || str(result["classification"]) != employee.Classification) {
			formulaMismatches++
		}
	}
	var latest *time.Time
	for _, employee := range rows {
		if latest == nil || employee.UpdatedAt.After(*latest) {
			t := employee.UpdatedAt
			latest = &t
		}
	}
	var lastSync *SyncEvent
	var syncEvent SyncEvent
	if a.db.Order("id DESC").Limit(1).Find(&syncEvent).RowsAffected > 0 {
		lastSync = &syncEvent
	}
	write(w, 200, map[string]any{"employeeCount": len(rows), "indicators": indicators, "fieldCompleteness": fieldCompleteness, "uniqueness": map[string]any{"duplicateNIP": duplicateNIPs, "duplicateNameRecords": duplicateNames, "nipConstraint": "Unique database index"}, "reconciliation": map[string]any{"openFindings": openFindings, "formulaMismatches": formulaMismatches, "formulaCheck": "Compared current stored score with active calculation criteria"}, "timeliness": map[string]any{"latestEmployeeUpdate": latest}, "syncStatus": lastSync, "accuracy": map[string]any{"sourceComparison": "Not inferable from master alone; see validation findings for source reconciliation"}, "dimensions": []map[string]any{{"name": "Completeness", "status": "measured"}, {"name": "Accuracy", "status": "source-dependent"}, {"name": "Consistency", "status": "measured by formula reconciliation"}, {"name": "Validity", "status": "measured by indicator bounds"}, {"name": "Uniqueness", "status": "NIP enforced unique; duplicate names reported"}, {"name": "Timeliness", "status": "latest database update"}}})
}
func (a *App) classification(w http.ResponseWriter, r *http.Request) {
	var rows []Employee
	a.db.Order("final desc").Find(&rows)
	write(w, 200, map[string]any{"data": rows, "total": len(rows)})
}
func (a *App) indicators(w http.ResponseWriter, r *http.Request) {
	var rows []Employee
	a.db.Where("scoring_complete = ?", true).Find(&rows)
	sums := map[string]float64{"K": 0, "S": 0, "A": 0}
	for _, e := range rows {
		sums["K"] += e.K
		sums["S"] += e.S
		sums["A"] += e.A
	}
	if len(rows) > 0 {
		for k, v := range sums {
			sums[k] = v / float64(len(rows))
		}
	}
	write(w, 200, map[string]any{"data": sums, "count": len(rows)})
}
func (a *App) assessmentResults(w http.ResponseWriter, r *http.Request) {
	var rows []Employee
	a.db.Find(&rows)
	counts := map[string]int{"I": 0, "II": 0, "III": 0, "unavailable": 0}
	for _, e := range rows {
		if _, ok := counts[e.Assessment]; ok {
			counts[e.Assessment]++
		} else {
			counts["unavailable"]++
		}
	}
	write(w, 200, map[string]any{"data": counts, "total": len(rows), "definition": "Stored assessment outcome"})
}
func (a *App) assessmentPeriods(w http.ResponseWriter, r *http.Request, id string) {
	if id != "" {
		periodID, err := strconv.ParseUint(id, 10, 64)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		var period AssessmentPeriod
		if a.db.First(&period, uint(periodID)).Error != nil {
			http.NotFound(w, r)
			return
		}
		var records []PeriodAssessment
		a.db.Where("period_id = ?", period.ID).Order("name ASC").Find(&records)
		data := make([]map[string]any, 0, len(records))
		for _, record := range records {
			var indicators map[string]any
			var performanceRatings []string
			_ = json.Unmarshal([]byte(record.Indicators), &indicators)
			_ = json.Unmarshal([]byte(record.PerformanceRates), &performanceRatings)
			data = append(data, map[string]any{"employeeId": record.EmployeeID, "nip": record.NIP, "name": record.Name, "K": record.K, "S": record.S, "A": record.A, "final": record.Final, "classification": record.Classification, "scoringComplete": record.ScoringComplete, "assessment": record.Assessment, "performanceRatings": performanceRatings, "indicators": indicators})
		}
		write(w, 200, map[string]any{"period": period, "data": data})
		return
	}
	var periods []AssessmentPeriod
	a.db.Order("year DESC, semester DESC").Find(&periods)
	data := make([]map[string]any, 0, len(periods))
	for _, period := range periods {
		var records []PeriodAssessment
		a.db.Where("period_id = ?", period.ID).Find(&records)
		counts := map[string]int{"I": 0, "II": 0, "III": 0, "incomplete": 0}
		indicatorSums := map[string]float64{}
		indicatorCounts := map[string]int{}
		sumK, sumS, sumA, sumFinal, complete := 0.0, 0.0, 0.0, 0.0, 0
		for _, record := range records {
			if record.ScoringComplete {
				complete++
				sumK += record.K
				sumS += record.S
				sumA += record.A
				sumFinal += record.Final
				counts[record.Classification]++
			} else {
				counts["incomplete"]++
			}
			var indicators map[string]any
			if json.Unmarshal([]byte(record.Indicators), &indicators) == nil {
				for key, value := range indicators {
					if score, ok := excelNumber(value); ok {
						indicatorSums[key] += score
						indicatorCounts[key]++
					}
				}
			}
		}
		averages := map[string]any{"K": nil, "S": nil, "A": nil, "final": nil}
		if complete > 0 {
			averages["K"] = sumK / float64(complete)
			averages["S"] = sumS / float64(complete)
			averages["A"] = sumA / float64(complete)
			averages["final"] = sumFinal / float64(complete)
		}
		indicatorAverages := map[string]any{}
		for key, sum := range indicatorSums {
			indicatorAverages[key] = sum / float64(indicatorCounts[key])
		}
		data = append(data, map[string]any{"id": period.ID, "key": period.Key, "label": period.Label, "year": period.Year, "semester": period.Semester, "status": period.Status, "sourceFile": period.SourceFile, "criteriaVersion": period.CriteriaVersion, "createdBy": period.CreatedBy, "createdAt": period.CreatedAt, "updatedAt": period.UpdatedAt, "employeeCount": len(records), "scoredCount": complete, "classification": counts, "averages": averages, "indicatorAverages": indicatorAverages})
	}
	write(w, 200, map[string]any{"data": data})
}
func validateAssessmentPeriod(year, semester int) error {
	if year == 0 && semester == 0 {
		return nil
	}
	if year < 2000 || year > 2100 {
		return errors.New("Tahun periode harus berada di antara 2000 dan 2100")
	}
	if semester != 1 && semester != 2 {
		return errors.New("Semester periode harus Semester 1 atau Semester 2")
	}
	return nil
}
func (a *App) listScoring() []map[string]any {
	var rows []Employee
	a.db.Order("name").Find(&rows)
	out := make([]map[string]any, 0, len(rows))
	for _, e := range rows {
		out = append(out, map[string]any{"employeeId": e.ID, "nip": e.NIP, "K": nullable(e.ScoringComplete, e.K), "S": nullable(e.ScoringComplete, e.S), "A": nullable(e.ScoringComplete, e.A), "final": nullable(e.ScoringComplete, e.Final), "classification": e.Classification, "complete": e.ScoringComplete})
	}
	return out
}
func nullable(complete bool, value float64) any {
	if !complete {
		return nil
	}
	return value
}
func (a *App) recalculate(w http.ResponseWriter, r *http.Request) {
	if current(r).Role == "viewer" {
		write(w, 403, nil)
		return
	}
	var rows []Employee
	a.db.Find(&rows)
	var active Criteria
	a.db.Where("active = ?", true).First(&active)
	complete, incomplete := 0, 0
	tx := a.db.Begin()
	for _, e := range rows {
		var inputs map[string]any
		_ = json.Unmarshal([]byte(e.Indicators), &inputs)
		result := a.calculate(inputs)
		if result["complete"] != true {
			e.ScoringComplete = false
			e.Classification = ""
			e.K = 0
			e.S = 0
			e.A = 0
			e.Final = 0
			incomplete++
		} else {
			k, s, aa, final := num(result["K"]), num(result["S"]), num(result["A"]), num(result["final"])
			classification := str(result["classification"])
			changed := !e.ScoringComplete || math.Abs(e.K-k) > 1e-8 || math.Abs(e.S-s) > 1e-8 || math.Abs(e.A-aa) > 1e-8 || math.Abs(e.Final-final) > 1e-8 || e.Classification != classification
			e.K, e.S, e.A, e.Final, e.Classification = k, s, aa, final, classification
			e.ScoringComplete = true
			if changed {
				tx.Create(&ScoringSnapshot{EmployeeID: e.ID, NIP: e.NIP, CriteriaVersion: active.Version, K: e.K, S: e.S, A: e.A, Final: e.Final, Classification: e.Classification, Inputs: e.Indicators})
			}
			complete++
		}
		tx.Save(&e)
	}
	if err := tx.Commit().Error; err != nil {
		write(w, 500, map[string]string{"error": "Recalculate gagal"})
		return
	}
	a.audit(r, "recalculate", "scoring", "", "", fmt.Sprintf("%d lengkap; %d belum lengkap", complete, incomplete), "Hitung ulang scoring aktif")
	write(w, 200, map[string]int{"complete": complete, "incomplete": incomplete})
}
func (a *App) listEmployees(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := a.db.Model(&Employee{})
	if position := strings.TrimSpace(q.Get("position")); position != "" {
		query = query.Where("position = ?", position)
	}
	if s := q.Get("q"); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		query = query.Where("lower(name) LIKE ? OR lower(n_ip) LIKE ? OR lower(position) LIKE ?", like, like, like)
	}
	if c := q.Get("classification"); c == "incomplete" {
		query = query.Where("scoring_complete = ?", false)
	} else if c != "" {
		query = query.Where("classification = ?", c)
	}
	var total int64
	query.Count(&total)
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 1 || limit > 200 {
		limit = 25
	}
	var rows []Employee
	sortKey := q.Get("sort")
	switch sortKey {
	case "name_desc":
		query.Order("name DESC").Order("id ASC")
	case "nip_asc":
		query.Order("n_ip ASC").Order("id ASC")
	case "final_desc":
		query.Order("scoring_complete DESC").Order("final DESC").Order("name ASC")
	case "final_asc":
		query.Order("scoring_complete DESC").Order("final ASC").Order("name ASC")
	case "classification_asc":
		query.Order("classification ASC").Order("name ASC")
	default:
		sortKey = "name_asc"
		query.Order("name ASC").Order("id ASC")
	}
	query.Offset((page - 1) * limit).Limit(limit).Find(&rows)
	public := make([]map[string]any, 0, len(rows))
	for _, e := range rows {
		public = append(public, publicEmployee(e))
	}
	write(w, 200, map[string]any{"data": public, "total": total, "page": page, "limit": limit, "sort": sortKey})
}
func (a *App) exportEmployees(w http.ResponseWriter, r *http.Request) {
	var rows []Employee
	query := a.db.Model(&Employee{})
	if c := r.URL.Query().Get("classification"); c == "incomplete" {
		query = query.Where("scoring_complete = ?", false)
	} else if c != "" {
		query = query.Where("classification = ?", c)
	}
	if q := strings.ToLower(r.URL.Query().Get("q")); q != "" {
		like := "%" + q + "%"
		query = query.Where("lower(name) LIKE ? OR lower(n_ip) LIKE ? OR lower(position) LIKE ?", like, like, like)
	}
	if position := strings.TrimSpace(r.URL.Query().Get("position")); position != "" {
		query = query.Where("position = ?", position)
	}
	sortKey := r.URL.Query().Get("sort")
	switch sortKey {
	case "name_desc":
		query.Order("name DESC").Order("id ASC")
	case "nip_asc":
		query.Order("n_ip ASC").Order("id ASC")
	case "final_desc":
		query.Order("scoring_complete DESC").Order("final DESC").Order("name ASC")
	case "final_asc":
		query.Order("scoring_complete DESC").Order("final ASC").Order("name ASC")
	case "classification_asc":
		query.Order("classification ASC").Order("name ASC")
	default:
		query.Order("name ASC").Order("id ASC")
	}
	if err := query.Find(&rows).Error; err != nil {
		log.Printf("employee export query failed: %v", err)
		write(w, http.StatusInternalServerError, map[string]string{"error": "Data pegawai gagal dibaca untuk ekspor"})
		return
	}
	headers := []string{"Nomor urut", "Nama Pegawai", "NIP", "Jabatan", "Pendidikan terakhir", "Riwayat assessment", "Hasil asesmen", "Jumlah pembelajaran", "Pembelajaran eligible", "Ragam jabatan", "Jumlah unit/profesi", "Kinerja 2 semester", "Sertifikasi", "Status sertifikasi", "Jumlah sertifikasi", "Sertifikasi eligible", "Indikator T · Pembelajaran eligible", "Indikator U · Ragam jabatan", "Indikator V · Jumlah profesi", "Indikator W · Assessment", "Indikator X · Kinerja", "Indikator Y · Sertifikasi eligible", "Indikator Z · Kehadiran", "Indikator AA · Hukuman disiplin", "Nilai K", "Nilai S", "Nilai A", "Nilai akhir", "Klasifikasi", "Sheet sumber", "Baris sumber"}
	if r.URL.Query().Get("format") == "xlsx" {
		f := excelize.NewFile()
		sheet := "Database Pegawai"
		f.SetSheetName("Sheet1", sheet)
		for c, v := range headers {
			cell, _ := excelize.CoordinatesToCellName(c+1, 1)
			_ = f.SetCellValue(sheet, cell, v)
		}
		for i, e := range rows {
			vals := employeeExportValues(e)
			for c, v := range vals {
				cell, _ := excelize.CoordinatesToCellName(c+1, i+2)
				_ = f.SetCellValue(sheet, cell, v)
			}
		}
		lastCell, _ := excelize.CoordinatesToCellName(len(headers), len(rows)+1)
		_ = f.SetSheetDimension(sheet, "A1:"+lastCell)
		_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
		_ = f.AutoFilter(sheet, "A1:"+lastCell, nil)
		buf, err := f.WriteToBuffer()
		if err != nil {
			write(w, 500, nil)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", "attachment; filename=database-pegawai-ksa.xlsx")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
	} else {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=database-pegawai-ksa.csv")
		cw := csv.NewWriter(w)
		_ = cw.Write(headers)
		for _, e := range rows {
			vals := employeeExportValues(e)
			strs := make([]string, len(vals))
			for i, v := range vals {
				strs[i] = csvCell(v)
			}
			_ = cw.Write(strs)
		}
		cw.Flush()
	}
	a.audit(r, "export", "employee", "", "", strconv.Itoa(len(rows)), "Ekspor master pegawai")
}
func employeeExportValues(e Employee) []any {
	var indicators map[string]any
	_ = json.Unmarshal([]byte(e.Indicators), &indicators)
	return []any{e.No, e.Name, e.NIP, e.Position, e.Education, e.AssessmentHistory, e.Assessment, e.LearningCount, e.LearningEligibleCount, e.RoleRangeCount, e.ProfessionCount, e.PerformanceSource, e.Certifications, e.CertStatus, e.CertCount, e.CertEligibleCount, indicators["learningEligible"], indicators["roleRange"], indicators["professionCount"], indicators["assessment"], indicators["performance"], indicators["certificationEligible"], indicators["attendance"], indicators["disciplinary"], nullable(e.ScoringComplete, e.K), nullable(e.ScoringComplete, e.S), nullable(e.ScoringComplete, e.A), nullable(e.ScoringComplete, e.Final), e.Classification, e.SourceSheet, e.SourceRow}
}
func (a *App) employeeRoute(w http.ResponseWriter, r *http.Request, idPath string) {
	parts := strings.Split(idPath, "/")
	var e Employee
	if a.db.First(&e, parts[0]).Error != nil {
		http.NotFound(w, r)
		return
	}
	if len(parts) > 1 && parts[1] == "scoring" {
		var indicators map[string]any
		_ = json.Unmarshal([]byte(e.Indicators), &indicators)
		sc := a.calculate(indicators)
		var history []ScoringSnapshot
		a.db.Where("employee_id = ?", e.ID).Order("criteria_version desc, id desc").Find(&history)
		write(w, 200, map[string]any{"employee": publicEmployee(e), "calculation": sc, "history": history, "sourceSheet": e.SourceSheet, "sourceRow": e.SourceRow})
		return
	}
	if len(parts) > 1 && parts[1] == "history" {
		var rows []AuditLog
		a.db.Where("entity = ? AND entity_id = ?", "employee", parts[0]).Order("id desc").Find(&rows)
		write(w, 200, map[string]any{"data": rows})
		return
	}
	if len(parts) > 1 && parts[1] == "period-history" && r.Method == http.MethodGet {
		var rows []PeriodAssessment
		a.db.Where("employee_id = ?", e.ID).Find(&rows)
		periodByID := map[uint]AssessmentPeriod{}
		var periods []AssessmentPeriod
		a.db.Find(&periods)
		for _, period := range periods {
			periodByID[period.ID] = period
		}
		sort.Slice(rows, func(i, j int) bool {
			left, right := periodByID[rows[i].PeriodID], periodByID[rows[j].PeriodID]
			if left.Year == right.Year {
				return left.Semester < right.Semester
			}
			return left.Year < right.Year
		})
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			var indicators map[string]any
			_ = json.Unmarshal([]byte(row.Indicators), &indicators)
			var performanceRatings []string
			_ = json.Unmarshal([]byte(row.PerformanceRates), &performanceRatings)
			period := periodByID[row.PeriodID]
			out = append(out, map[string]any{"id": row.ID, "periodId": row.PeriodID, "periodKey": period.Key, "periodLabel": period.Label, "year": period.Year, "semester": period.Semester, "nip": row.NIP, "name": row.Name, "criteriaVersion": row.CriteriaVersion, "K": row.K, "S": row.S, "A": row.A, "final": row.Final, "classification": row.Classification, "scoringComplete": row.ScoringComplete, "assessment": row.Assessment, "performanceRatings": performanceRatings, "indicators": indicators, "createdAt": row.CreatedAt})
		}
		write(w, 200, map[string]any{"data": out})
		return
	}
	if r.Method == "GET" {
		write(w, 200, publicEmployee(e))
		return
	}
	if r.Method == "PUT" {
		if current(r).Role == "viewer" {
			write(w, 403, map[string]string{"error": "Akses ditolak"})
			return
		}
		var in employeeInput
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in) != nil {
			write(w, 400, map[string]string{"error": "Body tidak valid"})
			return
		}
		in.Name = strings.TrimSpace(in.Name)
		in.NIP = strings.TrimSpace(in.NIP)
		if in.Name == "" || !validNIP(in.NIP) {
			write(w, 400, map[string]string{"error": "Nama wajib dan format NIP tidak valid"})
			return
		}
		if err := validateIndicatorValues(in.Indicators); err != nil {
			write(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if err := validateStructuredEmployeeInput(in); err != nil {
			write(w, 400, map[string]string{"error": err.Error()})
			return
		}
		var dupe int64
		a.db.Model(&Employee{}).Where("n_ip = ? AND id <> ?", in.NIP, e.ID).Count(&dupe)
		if dupe > 0 {
			write(w, 409, map[string]string{"error": "NIP sudah digunakan"})
			return
		}
		before := mustJSON(publicEmployee(e))
		applyEmployeeInput(&e, in)
		calculation := a.calculate(employeeIndicators(e))
		if calculation["complete"] == true {
			e.K = num(calculation["K"])
			e.S = num(calculation["S"])
			e.A = num(calculation["A"])
			e.Final = num(calculation["final"])
			e.Classification = str(calculation["classification"])
			e.ScoringComplete = true
		} else {
			e.K = 0
			e.S = 0
			e.A = 0
			e.Final = 0
			e.Classification = ""
			e.ScoringComplete = false
		}
		if err := a.db.Save(&e).Error; err != nil {
			write(w, 409, map[string]string{"error": "NIP sudah digunakan"})
			return
		}
		if e.Classification != "" {
			a.saveScoringSnapshot(e)
		}
		a.audit(r, "edit", "employee", parts[0], before, mustJSON(publicEmployee(e)), "Pembaruan data pegawai")
		a.mirrorEmployeeToRaw(e)
		write(w, 200, publicEmployee(e))
		return
	}
	if r.Method == "DELETE" {
		if current(r).Role != "administrator" {
			write(w, 403, nil)
			return
		}
		a.db.Delete(&e)
		a.db.Where("n_ip = ?", e.NIP).Delete(&RawRecord{})
		a.audit(r, "delete", "employee", parts[0], mustJSON(e), "", "Hapus pegawai")
		write(w, 200, map[string]bool{"ok": true})
		return
	}
	write(w, 405, nil)
}
func publicEmployee(e Employee) map[string]any {
	var out map[string]any
	b, _ := json.Marshal(e)
	_ = json.Unmarshal(b, &out)
	var indicators map[string]any
	_ = json.Unmarshal([]byte(e.Indicators), &indicators)
	out["indicators"] = indicators
	attended, assessmentDate := assessmentHistoryFields(e.AssessmentHistory)
	if e.AssessmentAttended != nil {
		attended = *e.AssessmentAttended
		assessmentDate = e.AssessmentDate
	}
	out["assessmentAttended"] = attended
	out["assessmentDate"] = assessmentDate
	var ratings []string
	if e.PerformanceRatings != "" {
		_ = json.Unmarshal([]byte(e.PerformanceRatings), &ratings)
	}
	if ratings == nil {
		ratings = parsePerformanceRatings(e.PerformanceSource)
	}
	out["performanceRatings"] = ratings
	items := parseCertificationItems(e.Certifications)
	if e.CertificationItems != "" {
		var stored []string
		if json.Unmarshal([]byte(e.CertificationItems), &stored) == nil {
			items = cleanCertificationItems(stored)
		}
	}
	out["certificationItems"] = items
	out["certCount"] = len(items)
	out["scoringComplete"] = e.ScoringComplete
	if e.ScoringSource != "" {
		var sourceResult any
		_ = json.Unmarshal([]byte(e.ScoringSource), &sourceResult)
		out["sourceWorkbookScore"] = sourceResult
	}
	if !e.ScoringComplete {
		out["K"] = nil
		out["S"] = nil
		out["A"] = nil
		out["final"] = nil
		out["classification"] = ""
	}
	return out
}
func indicatorMaximum(key string) float64 {
	if key == "performance" || key == "indicator_performance" {
		return 150
	}
	return 100
}
func validateIndicatorValues(indicators map[string]any) error {
	for key, value := range indicators {
		if value == nil || strings.TrimSpace(fmt.Sprint(value)) == "" {
			continue
		}
		n, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(value)), 64)
		max := indicatorMaximum(key)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > max {
			return fmt.Errorf("Indikator %s harus berupa angka antara 0 dan %g", key, max)
		}
	}
	return nil
}
func score(m map[string]any) map[string]any {
	return scoreWithCriteria(m, map[string]float64{"K": .4, "S": .4, "A": .2}, map[string]float64{"I": 85, "II": 65})
}
func average(m map[string]any, keys ...string) (float64, bool) {
	sum, count := 0.0, 0
	for _, key := range keys {
		value, ok := excelNumber(m[key])
		if !ok { // Excel AVERAGE ignores blank and text cells.
			continue
		}
		sum += value
		count++
	}
	if count == 0 {
		return 0, false
	}
	return sum / float64(count), true
}
func excelNumber(value any) (float64, bool) {
	switch number := value.(type) {
	case float64:
		return number, !math.IsNaN(number) && !math.IsInf(number, 0)
	case float32:
		return float64(number), !math.IsNaN(float64(number)) && !math.IsInf(float64(number), 0)
	case int:
		return float64(number), true
	case int64:
		return float64(number), true
	case json.Number:
		n, err := number.Float64()
		return n, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
	default:
		return 0, false
	}
}

func missingKeys(m map[string]any) []string {
	out := []string{}
	for _, k := range []string{"learningEligible", "roleRange", "professionCount", "assessment", "performance", "certificationEligible", "attendance", "disciplinary"} {
		if _, ok := m[k].(float64); !ok {
			out = append(out, k)
		}
	}
	return out
}
func (a *App) createEmployee(w http.ResponseWriter, r *http.Request) {
	if current(r).Role == "viewer" {
		write(w, 403, nil)
		return
	}
	var in employeeInput
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in) != nil {
		write(w, 400, nil)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.NIP = strings.TrimSpace(in.NIP)
	if in.Name == "" || !validNIP(in.NIP) {
		write(w, 400, map[string]string{"error": "Nama wajib dan format NIP tidak valid"})
		return
	}
	if err := validateIndicatorValues(in.Indicators); err != nil {
		write(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if err := validateStructuredEmployeeInput(in); err != nil {
		write(w, 400, map[string]string{"error": err.Error()})
		return
	}
	var duplicate int64
	a.db.Model(&Employee{}).Where("n_ip = ?", in.NIP).Count(&duplicate)
	if duplicate > 0 {
		write(w, 409, map[string]string{"error": "NIP sudah terdaftar"})
		return
	}
	e := Employee{SourceID: "manual:" + in.NIP}
	applyEmployeeInput(&e, in)
	calc := a.calculate(employeeIndicators(e))
	if calc["complete"] == true {
		e.K = num(calc["K"])
		e.S = num(calc["S"])
		e.A = num(calc["A"])
		e.Final = num(calc["final"])
		e.Classification = str(calc["classification"])
		e.ScoringComplete = true
	}
	if err := a.db.Create(&e).Error; err != nil {
		write(w, 409, map[string]string{"error": "Data pegawai tidak valid"})
		return
	}
	if e.Classification != "" {
		a.saveScoringSnapshot(e)
	}
	a.audit(r, "create", "employee", strconv.Itoa(int(e.ID)), "", mustJSON(publicEmployee(e)), "Tambah pegawai")
	a.mirrorEmployeeToRaw(e)
	write(w, 201, publicEmployee(e))
}

func (a *App) bulkDeleteEmployees(w http.ResponseWriter, r *http.Request) {
	if current(r).Role != "administrator" {
		write(w, 403, map[string]string{"error": "Hanya administrator dapat menghapus data pegawai"})
		return
	}
	var in struct {
		IDs          []uint `json:"ids"`
		All          bool   `json:"all"`
		Confirmation string `json:"confirmation"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in) != nil {
		write(w, 400, map[string]string{"error": "Permintaan tidak valid"})
		return
	}
	if in.All && in.Confirmation != "HAPUS SEMUA PEGAWAI" {
		write(w, 400, map[string]string{"error": "Konfirmasi hapus semua tidak sesuai"})
		return
	}
	if !in.All && (len(in.IDs) == 0 || len(in.IDs) > 5000) {
		write(w, 400, map[string]string{"error": "Pilih 1–5000 pegawai untuk dihapus"})
		return
	}
	var rows []Employee
	query := a.db.Order("id")
	if !in.All {
		query = query.Where("id IN ?", in.IDs)
	}
	if err := query.Find(&rows).Error; err != nil {
		write(w, 500, nil)
		return
	}
	if len(rows) == 0 {
		write(w, 200, map[string]int{"deleted": 0})
		return
	}
	tx := a.db.Begin()
	for _, e := range rows {
		if err := tx.Delete(&e).Error; err != nil {
			tx.Rollback()
			write(w, 500, map[string]string{"error": "Penghapusan dibatalkan karena gagal menyimpan perubahan"})
			return
		}
		if err := tx.Where("n_ip = ?", e.NIP).Delete(&RawRecord{}).Error; err != nil {
			tx.Rollback()
			write(w, 500, map[string]string{"error": "Penghapusan dibatalkan karena gagal memperbarui sumber data"})
			return
		}
	}
	if err := tx.Commit().Error; err != nil {
		write(w, 500, map[string]string{"error": "Penghapusan gagal"})
		return
	}
	a.audit(r, "bulk_delete", "employee", "", strconv.Itoa(len(rows)), "", "Hapus seluruh pegawai")
	write(w, 200, map[string]int{"deleted": len(rows)})
}

func rawDataFromEmployee(e Employee) map[string]any {
	var indicators map[string]any
	_ = json.Unmarshal([]byte(e.Indicators), &indicators)
	return map[string]any{"no": e.No, "name": e.Name, "nip": e.NIP, "position": e.Position, "education": e.Education, "assessmentHistory": e.AssessmentHistory, "assessment": e.Assessment, "learningCount": e.LearningCount, "learningEligibleCount": e.LearningEligibleCount, "roleRangeCount": e.RoleRangeCount, "professionCount": e.ProfessionCount, "performanceSource": e.PerformanceSource, "certifications": e.Certifications, "certStatus": e.CertStatus, "certCount": e.CertCount, "certEligibleCount": e.CertEligibleCount, "note": e.Note, "indicator_learningEligible": indicators["learningEligible"], "indicator_roleRange": indicators["roleRange"], "indicator_professionCount": indicators["professionCount"], "indicator_assessment": indicators["assessment"], "indicator_performance": indicators["performance"], "indicator_certificationEligible": indicators["certificationEligible"], "indicator_attendance": indicators["attendance"], "indicator_disciplinary": indicators["disciplinary"], "sourceSheet": e.SourceSheet, "sourceRow": e.SourceRow}
}
func (a *App) mirrorEmployeeToRaw(e Employee) {
	data := mustJSON(rawDataFromEmployee(e))
	var row RawRecord
	if a.db.Where("n_ip = ?", e.NIP).First(&row).Error == nil {
		row.Name = e.Name
		row.Data = data
		row.Draft = false
		a.db.Save(&row)
		return
	}
	a.db.Create(&RawRecord{NIP: e.NIP, Name: e.Name, Data: data, Draft: false})
}

var googleEmployeeHeaders = []string{"Nomor urut", "Nama Pegawai", "NIP", "Jabatan", "Pendidikan terakhir", "Riwayat assessment", "Hasil asesmen", "Jumlah pembelajaran", "Pembelajaran eligible", "Ragam jabatan", "Jumlah unit/profesi", "Kinerja 2 semester", "Sertifikasi", "Status sertifikasi", "Jumlah sertifikasi", "Sertifikasi eligible", "Indikator T · Pembelajaran eligible", "Indikator U · Ragam jabatan", "Indikator V · Jumlah profesi", "Indikator W · Assessment", "Indikator X · Kinerja", "Indikator Y · Sertifikasi eligible", "Indikator Z · Kehadiran", "Indikator AA · Hukuman disiplin", "Nilai K", "Nilai S", "Nilai A", "Nilai akhir", "Klasifikasi", "Sheet sumber", "Baris sumber"}

func (a *App) googleEmployees(w http.ResponseWriter, r *http.Request) {
	if current(r).Role == "viewer" {
		write(w, 403, nil)
		return
	}
	var rows []Employee
	if err := a.db.Order("name").Find(&rows).Error; err != nil {
		write(w, 500, nil)
		return
	}
	values := make([][]any, 0, len(rows)+1)
	values = append(values, anyRow(googleEmployeeHeaders))
	for _, e := range rows {
		values = append(values, employeeExportValues(e))
	}
	write(w, 200, map[string]any{"headers": googleEmployeeHeaders, "values": values, "count": len(rows)})
}
func anyRow(in []string) []any {
	out := make([]any, len(in))
	for i, v := range in {
		out[i] = v
	}
	return out
}
func (a *App) googleSyncStatus(w http.ResponseWriter, r *http.Request) {
	var last SyncEvent
	err := a.db.Where("provider = ?", "google_sheets").Order("id desc").First(&last).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		write(w, 200, map[string]any{"configured": false, "last": nil})
		return
	}
	if err != nil {
		write(w, http.StatusInternalServerError, map[string]string{"error": "Status sinkronisasi Google tidak dapat dibaca"})
		return
	}
	lastStatus := map[string]any{
		"status":    last.Status,
		"operation": last.Operation,
		"createdAt": last.CreatedAt,
		"rows":      last.Rows,
	}
	if current(r).Role != "viewer" {
		lastStatus["message"] = last.Message
	}
	write(w, 200, map[string]any{"configured": true, "last": lastStatus})
}
func (a *App) recordGoogleSync(w http.ResponseWriter, r *http.Request) {
	if current(r).Role == "viewer" {
		write(w, 403, nil)
		return
	}
	var in struct {
		Operation     string `json:"operation"`
		Status        string `json:"status"`
		SpreadsheetID string `json:"spreadsheetId"`
		Range         string `json:"range"`
		Rows          int    `json:"rows"`
		Message       string `json:"message"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in) != nil || (in.Operation != "pull" && in.Operation != "push") || (in.Status != "success" && in.Status != "error") || in.Rows < 0 || in.Rows > 100000 {
		write(w, 400, map[string]string{"error": "Status sinkronisasi tidak valid"})
		return
	}
	e := SyncEvent{Provider: "google_sheets", Operation: in.Operation, Status: in.Status, SpreadsheetID: in.SpreadsheetID, SheetRange: in.Range, Rows: in.Rows, Message: in.Message, Actor: current(r).Username}
	if err := a.db.Create(&e).Error; err != nil {
		write(w, 500, nil)
		return
	}
	a.audit(r, "google_sheets_"+in.Operation, "integration", in.SpreadsheetID, "", mustJSON(e), in.Message)
	write(w, 201, e)
}
func googleCell(row []any, index int) string {
	if index < 0 || index >= len(row) || row[index] == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(row[index]))
}
func googleNumber(s string) any {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, ",", ".")
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return s
	}
	return n
}
func (a *App) googlePull(w http.ResponseWriter, r *http.Request) {
	if current(r).Role == "viewer" {
		write(w, 403, nil)
		return
	}
	var in struct {
		SpreadsheetID string  `json:"spreadsheetId"`
		Range         string  `json:"range"`
		Values        [][]any `json:"values"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 12<<20)).Decode(&in) != nil || len(in.Values) < 2 || len(in.Values) > 5001 {
		write(w, 400, map[string]string{"error": "Data Sheets harus memuat header dan maksimal 5000 baris"})
		return
	}
	indexes := map[string]int{}
	for i, v := range in.Values[0] {
		indexes[strings.ToLower(strings.TrimSpace(fmt.Sprint(v)))] = i
	}
	required := []string{"nama pegawai", "nip", "indikator t · pembelajaran eligible", "indikator u · ragam jabatan", "indikator v · jumlah profesi", "indikator w · assessment", "indikator x · kinerja", "indikator y · sertifikasi eligible", "indikator z · kehadiran", "indikator aa · hukuman disiplin"}
	for _, name := range required {
		if _, ok := indexes[name]; !ok {
			write(w, 400, map[string]string{"error": "Kolom wajib tidak ditemukan: " + name})
			return
		}
	}
	rows := in.Values[1:]
	seen := map[string]bool{}
	inputs := make([]employeeInput, 0, len(rows))
	for i, row := range rows {
		get := func(label string) string {
			key := strings.ToLower(label)
			if ix, ok := indexes[key]; ok {
				return googleCell(row, ix)
			}
			return ""
		}
		nip := get("NIP")
		name := get("Nama Pegawai")
		if name == "" || !validNIP(nip) || seen[nip] {
			write(w, 400, map[string]string{"error": fmt.Sprintf("Baris %d memiliki nama/NIP kosong, tidak valid, atau duplikat", i+2)})
			return
		}
		seen[nip] = true
		ind := map[string]any{"learningEligible": googleNumber(get("Indikator T · Pembelajaran eligible")), "roleRange": googleNumber(get("Indikator U · Ragam jabatan")), "professionCount": googleNumber(get("Indikator V · Jumlah profesi")), "assessment": googleNumber(get("Indikator W · Assessment")), "performance": googleNumber(get("Indikator X · Kinerja")), "certificationEligible": googleNumber(get("Indikator Y · Sertifikasi eligible")), "attendance": googleNumber(get("Indikator Z · Kehadiran")), "disciplinary": googleNumber(get("Indikator AA · Hukuman disiplin"))}
		if err := validateIndicatorValues(ind); err != nil {
			write(w, 400, map[string]string{"error": fmt.Sprintf("Baris %d: %s", i+2, err.Error())})
			return
		}
		getOpt := func(label string) any {
			if ix, ok := indexes[strings.ToLower(label)]; ok {
				return googleNumber(googleCell(row, ix))
			}
			return nil
		}
		inputs = append(inputs, employeeInput{No: int(num(getOpt("Nomor urut"))), Name: name, NIP: nip, Position: get("Jabatan"), Education: get("Pendidikan terakhir"), AssessmentHistory: get("Riwayat assessment"), Assessment: func() string {
			if value := get("Hasil asesmen"); value != "" {
				return value
			}
			return get("Rekomendasi assessment")
		}(), LearningCount: getOpt("Jumlah pembelajaran"), LearningEligibleCount: getOpt("Pembelajaran eligible"), RoleRangeCount: getOpt("Ragam jabatan"), ProfessionCount: getOpt("Jumlah unit/profesi"), PerformanceSource: get("Kinerja 2 semester"), Certifications: get("Sertifikasi"), CertStatus: get("Status sertifikasi"), CertCount: getOpt("Jumlah sertifikasi"), CertEligibleCount: getOpt("Sertifikasi eligible"), Indicators: ind})
	}
	tx := a.db.Begin()
	changed := 0
	for i, inRow := range inputs {
		var e Employee
		err := tx.Where("n_ip = ?", inRow.NIP).First(&e).Error
		if err != nil {
			e = Employee{SourceID: "google:" + inRow.NIP}
		}
		oldID, oldComplete, oldK, oldS, oldA, oldFinal, oldClass, oldIndicators := e.ID, e.ScoringComplete, e.K, e.S, e.A, e.Final, e.Classification, e.Indicators
		applyEmployeeInput(&e, inRow)
		e.SourceSheet = "Google Sheets"
		e.SourceRow = i + 2
		calc := a.calculate(employeeIndicators(e))
		if calc["complete"] == true {
			e.K = num(calc["K"])
			e.S = num(calc["S"])
			e.A = num(calc["A"])
			e.Final = num(calc["final"])
			e.Classification = str(calc["classification"])
			e.ScoringComplete = true
		} else {
			e.K = 0
			e.S = 0
			e.A = 0
			e.Final = 0
			e.Classification = ""
			e.ScoringComplete = false
		}
		if e.ID == 0 {
			if err = tx.Create(&e).Error; err != nil {
				tx.Rollback()
				write(w, 409, map[string]string{"error": "Sinkronisasi dibatalkan: NIP sudah digunakan"})
				return
			}
		} else if err = tx.Save(&e).Error; err != nil {
			tx.Rollback()
			write(w, 500, map[string]string{"error": "Sinkronisasi dibatalkan karena gagal memperbarui database"})
			return
		}
		if e.ScoringComplete && (oldID == 0 || !oldComplete || math.Abs(oldK-e.K) > 1e-8 || math.Abs(oldS-e.S) > 1e-8 || math.Abs(oldA-e.A) > 1e-8 || math.Abs(oldFinal-e.Final) > 1e-8 || oldClass != e.Classification || oldIndicators != e.Indicators) {
			var c Criteria
			tx.Where("active = ?", true).First(&c)
			tx.Create(&ScoringSnapshot{EmployeeID: e.ID, NIP: e.NIP, CriteriaVersion: c.Version, K: e.K, S: e.S, A: e.A, Final: e.Final, Classification: e.Classification, Inputs: e.Indicators})
		}
		data := mustJSON(rawDataFromEmployee(e))
		var raw RawRecord
		if tx.Where("n_ip = ?", e.NIP).First(&raw).Error == nil {
			raw.Name = e.Name
			raw.Data = data
			raw.Draft = false
			tx.Save(&raw)
		} else {
			tx.Create(&RawRecord{NIP: e.NIP, Name: e.Name, Data: data})
		}
		changed++
	}
	if err := tx.Commit().Error; err != nil {
		write(w, 500, map[string]string{"error": "Sinkronisasi gagal; transaksi tidak tersimpan"})
		return
	}
	a.audit(r, "google_sheets_pull", "employee", "", "", strconv.Itoa(changed), "Sinkronisasi Google Sheets memperbarui database")
	write(w, 200, map[string]int{"updated": changed, "rows": len(rows)})
}
func (a *App) saveScoringSnapshot(e Employee) {
	var c Criteria
	a.db.Where("active = ?", true).First(&c)
	a.db.Create(&ScoringSnapshot{EmployeeID: e.ID, NIP: e.NIP, CriteriaVersion: c.Version, K: e.K, S: e.S, A: e.A, Final: e.Final, Classification: e.Classification, Inputs: e.Indicators})
}
func validNIP(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._/-", r)) {
			return false
		}
	}
	return true
}
func (a *App) users(w http.ResponseWriter, r *http.Request) {
	if current(r).Role != "administrator" {
		write(w, 403, map[string]string{"error": "Hanya administrator dapat mengelola pengguna"})
		return
	}
	if r.Method == http.MethodGet {
		var users []User
		a.db.Select("id", "username", "role", "created_at").Order("username").Find(&users)
		write(w, 200, map[string]any{"data": users})
		return
	}
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in) != nil {
		write(w, 400, map[string]string{"error": "Data akun tidak valid"})
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if len(in.Username) < 3 || len(in.Username) > 100 || len(in.Password) < 12 || len(in.Password) > 72 {
		write(w, 400, map[string]string{"error": "Username 3–100 karakter; kata sandi 12–72 byte"})
		return
	}
	if in.Role != "administrator" && in.Role != "hr_manager" && in.Role != "viewer" {
		write(w, 400, map[string]string{"error": "Role tidak dikenal"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		write(w, 500, nil)
		return
	}
	u := User{Username: in.Username, PasswordHash: string(hash), Role: in.Role}
	if a.db.Create(&u).Error != nil {
		write(w, 409, map[string]string{"error": "Username sudah digunakan"})
		return
	}
	a.audit(r, "create", "user", strconv.Itoa(int(u.ID)), "", mustJSON(u), "Buat pengguna")
	write(w, 201, u)
}
func (a *App) userRoute(w http.ResponseWriter, r *http.Request, idPath string) {
	if current(r).Role != "administrator" {
		write(w, 403, map[string]string{"error": "Hanya administrator dapat mengelola akun"})
		return
	}
	id, err := strconv.Atoi(idPath)
	if err != nil || id <= 0 {
		write(w, 400, map[string]string{"error": "ID akun tidak valid"})
		return
	}
	var u User
	if a.db.First(&u, id).Error != nil {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPatch {
		var in struct {
			Username string `json:"username"`
			Role     string `json:"role"`
			Password string `json:"password"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in) != nil {
			write(w, 400, nil)
			return
		}
		if len(strings.TrimSpace(in.Username)) < 3 || len(strings.TrimSpace(in.Username)) > 100 || (in.Role != "administrator" && in.Role != "hr_manager" && in.Role != "viewer") || (in.Password != "" && (len(in.Password) < 12 || len(in.Password) > 72)) {
			write(w, 400, map[string]string{"error": "Username 3–100 karakter; kata sandi 12–72 byte"})
			return
		}
		if u.Role == "administrator" && in.Role != "administrator" {
			var admins int64
			a.db.Model(&User{}).Where("role = ?", "administrator").Count(&admins)
			if admins <= 1 {
				write(w, 409, map[string]string{"error": "Peran administrator terakhir tidak dapat diturunkan"})
				return
			}
		}
		before := mustJSON(map[string]any{"id": u.ID, "username": u.Username, "role": u.Role})
		u.Username = strings.TrimSpace(in.Username)
		u.Role = in.Role
		if in.Password != "" {
			hash, e := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
			if e != nil {
				write(w, 500, nil)
				return
			}
			u.PasswordHash = string(hash)
		}
		if a.db.Save(&u).Error != nil {
			write(w, 409, map[string]string{"error": "Username sudah dipakai"})
			return
		}
		a.audit(r, "update", "user", strconv.Itoa(id), before, mustJSON(map[string]any{"id": u.ID, "username": u.Username, "role": u.Role}), "Perbarui akun")
		write(w, 200, map[string]any{"id": u.ID, "username": u.Username, "role": u.Role, "createdAt": u.CreatedAt})
		return
	}
	if r.Method == http.MethodDelete {
		if uint(id) == current(r).ID {
			write(w, 409, map[string]string{"error": "Akun yang sedang digunakan tidak dapat dihapus"})
			return
		}
		if u.Role == "administrator" {
			var admins int64
			a.db.Model(&User{}).Where("role = ?", "administrator").Count(&admins)
			if admins <= 1 {
				write(w, 409, map[string]string{"error": "Administrator terakhir tidak dapat dihapus"})
				return
			}
		}
		a.db.Delete(&u)
		a.audit(r, "delete", "user", strconv.Itoa(id), u.Username, "", "Hapus akun")
		write(w, 200, map[string]bool{"ok": true})
		return
	}
	write(w, 405, nil)
}
func (a *App) changeOwnPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in) != nil || len(in.NewPassword) < 12 || len(in.NewPassword) > 72 {
		write(w, 400, map[string]string{"error": "Kata sandi baru wajib 12–72 byte"})
		return
	}
	u := current(r)
	var stored User
	if a.db.First(&stored, u.ID).Error != nil || bcrypt.CompareHashAndPassword([]byte(stored.PasswordHash), []byte(in.CurrentPassword)) != nil {
		write(w, 403, map[string]string{"error": "Kata sandi saat ini tidak sesuai"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		write(w, 500, nil)
		return
	}
	stored.PasswordHash = string(hash)
	if a.db.Save(&stored).Error != nil {
		write(w, 500, nil)
		return
	}
	a.audit(r, "password_change", "user", strconv.Itoa(int(u.ID)), "", "", "Pengguna mengganti kata sandi")
	write(w, 200, map[string]bool{"ok": true})
}
func (a *App) criteria(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		if current(r).Role != "administrator" {
			write(w, 403, map[string]string{"error": "Hanya administrator dapat mengubah kriteria"})
			return
		}
		var cfg struct {
			Weights        map[string]float64 `json:"weights"`
			Thresholds     map[string]float64 `json:"thresholds"`
			SourceCriteria any                `json:"sourceCriteria"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&cfg) != nil {
			write(w, 400, map[string]string{"error": "Konfigurasi tidak valid"})
			return
		}
		if cfg.Weights["K"] != .4 || cfg.Weights["S"] != .4 || cfg.Weights["A"] != .2 || cfg.Thresholds["I"] != 85 || cfg.Thresholds["II"] != 65 {
			write(w, 400, map[string]string{"error": "Bobot dan ambang klasifikasi mengikuti aturan penilaian aktif: K/S/A = 40/40/20 dan I ≥85, II ≥65"})
			return
		}
		tx := a.db.Begin()
		var active Criteria
		tx.Where("active = ?", true).First(&active)
		active.Active = false
		tx.Save(&active)
		var max int
		tx.Model(&Criteria{}).Select("COALESCE(MAX(version),0)").Scan(&max)
		var previous map[string]any
		_ = json.Unmarshal([]byte(active.Config), &previous)
		sourceCriteria := cfg.SourceCriteria
		if sourceCriteria == nil {
			sourceCriteria = previous["sourceCriteria"]
		}
		raw := mustJSON(map[string]any{"weights": cfg.Weights, "thresholds": cfg.Thresholds, "source": "Konfigurasi terkelola", "sourceCriteria": sourceCriteria})
		c := Criteria{Version: max + 1, Config: raw, Active: true, CreatedBy: current(r).Username}
		if tx.Create(&c).Error != nil {
			tx.Rollback()
			write(w, 500, nil)
			return
		}
		var employees []Employee
		tx.Find(&employees)
		for _, e := range employees {
			var inputs map[string]any
			_ = json.Unmarshal([]byte(e.Indicators), &inputs)
			result := scoreWithCriteria(inputs, cfg.Weights, cfg.Thresholds)
			if result["complete"] != true {
				continue
			}
			tx.Create(&ScoringSnapshot{EmployeeID: e.ID, NIP: e.NIP, CriteriaVersion: max + 1, K: num(result["K"]), S: num(result["S"]), A: num(result["A"]), Final: num(result["final"]), Classification: str(result["classification"]), Inputs: e.Indicators})
			e.K = num(result["K"])
			e.S = num(result["S"])
			e.A = num(result["A"])
			e.Final = num(result["final"])
			e.Classification = str(result["classification"])
			e.ScoringComplete = true
			tx.Save(&e)
		}
		if tx.Commit().Error != nil {
			write(w, 500, nil)
			return
		}
		a.audit(r, "criteria_update", "criteria", strconv.Itoa(max+1), active.Config, raw, "Versi kriteria baru dan recalculate")
		write(w, 201, c)
		return
	}
	var c Criteria
	a.db.Where("active = ?", true).First(&c)
	var cfg any
	_ = json.Unmarshal([]byte(c.Config), &cfg)
	var history []Criteria
	a.db.Order("version desc").Find(&history)
	write(w, 200, map[string]any{"active": cfg, "history": history})
}
func (a *App) calculate(m map[string]any) map[string]any {
	var c Criteria
	a.db.Where("active = ?", true).First(&c)
	weights, thresholds := criteriaParameters(c)
	return scoreWithCriteria(m, weights, thresholds)
}
func criteriaParameters(c Criteria) (map[string]float64, map[string]float64) {
	var cfg struct {
		Weights    map[string]float64 `json:"weights"`
		Thresholds map[string]float64 `json:"thresholds"`
	}
	_ = json.Unmarshal([]byte(c.Config), &cfg)
	if cfg.Weights == nil {
		cfg.Weights = map[string]float64{"K": .4, "S": .4, "A": .2}
	}
	if cfg.Thresholds == nil {
		cfg.Thresholds = map[string]float64{"I": 85, "II": 65}
	}
	return cfg.Weights, cfg.Thresholds
}
func scoreWithCriteria(m map[string]any, w map[string]float64, t map[string]float64) map[string]any {
	if err := validateIndicatorValues(m); err != nil {
		return map[string]any{"complete": false, "invalid": err.Error(), "missing": missingKeys(m)}
	}
	k, ok1 := average(m, "learningEligible", "roleRange", "professionCount")
	s, ok2 := average(m, "assessment", "performance", "certificationEligible")
	aa, ok3 := average(m, "attendance", "disciplinary")
	if !ok1 || !ok2 || !ok3 {
		return map[string]any{"complete": false, "missing": missingKeys(m)}
	}
	final := k*w["K"] + s*w["S"] + aa*w["A"]
	c := "III"
	if final >= t["I"] {
		c = "I"
	} else if final >= t["II"] {
		c = "II"
	}
	return map[string]any{"complete": true, "K": k, "S": s, "A": aa, "final": final, "classification": c, "weights": w, "formula": "K×wK + S×wS + A×wA"}
}
func (a *App) rawList(w http.ResponseWriter, r *http.Request) {
	var rows []RawRecord
	a.db.Order("id").Find(&rows)
	data := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		var raw any
		_ = json.Unmarshal([]byte(row.Data), &raw)
		data = append(data, map[string]any{"id": row.ID, "nip": row.NIP, "name": row.Name, "data": raw, "draft": row.Draft, "createdAt": row.CreatedAt, "updatedAt": row.UpdatedAt})
	}
	write(w, 200, map[string]any{"data": data})
}

func (a *App) rawPublishBatch(w http.ResponseWriter, r *http.Request) {
	if current(r).Role == "viewer" {
		write(w, http.StatusForbidden, nil)
		return
	}
	var in struct {
		IDs []uint `json:"ids"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in) != nil || len(in.IDs) == 0 || len(in.IDs) > 500 {
		write(w, http.StatusBadRequest, map[string]string{"error": "Pilih 1–500 ID draft yang valid"})
		return
	}
	validationResponse := httptest.NewRecorder()
	a.runValidation(validationResponse, r)
	if validationResponse.Code < 200 || validationResponse.Code >= 300 {
		write(w, http.StatusInternalServerError, map[string]string{"error": "Validasi data gagal dijalankan"})
		return
	}
	published := 0
	held := make([]map[string]any, 0)
	seen := make(map[uint]bool, len(in.IDs))
	for _, id := range in.IDs {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		request := r.Clone(r.Context())
		request.URL.Path = "/api/v1/raw-data/" + strconv.FormatUint(uint64(id), 10) + "/publish"
		response := httptest.NewRecorder()
		a.rawRoute(response, request, strconv.FormatUint(uint64(id), 10))
		if response.Code >= 200 && response.Code < 300 {
			published++
			continue
		}
		var body map[string]any
		_ = json.Unmarshal(response.Body.Bytes(), &body)
		held = append(held, map[string]any{"id": id, "reason": str(body["error"])})
	}
	write(w, http.StatusOK, map[string]any{"published": published, "held": held})
}

func (a *App) rawRoute(w http.ResponseWriter, r *http.Request, id string) {
	var row RawRecord
	if a.db.First(&row, id).Error != nil {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodDelete {
		if current(r).Role != "administrator" {
			write(w, 403, nil)
			return
		}
		before := row.Data
		a.db.Delete(&row)
		a.audit(r, "delete", "raw_data", id, before, "", "Hapus baris RAW")
		write(w, 200, map[string]bool{"ok": true})
		return
	}
	if r.Method == http.MethodPut {
		if current(r).Role == "viewer" {
			write(w, 403, nil)
			return
		}
		var in map[string]any
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in) != nil {
			write(w, 400, nil)
			return
		}
		before := row.Data
		row.Name, row.NIP, row.Data = strings.TrimSpace(str(in["name"])), strings.TrimSpace(str(in["nip"])), mustJSON(in)
		if !validNIP(row.NIP) || row.Name == "" {
			write(w, 400, map[string]string{"error": "Nama wajib dan format NIP tidak valid"})
			return
		}
		var count int64
		a.db.Model(&RawRecord{}).Where("n_ip = ? AND id <> ?", row.NIP, row.ID).Count(&count)
		if count > 0 {
			write(w, 409, map[string]string{"error": "NIP duplikat"})
			return
		}
		row.Draft = true
		a.db.Save(&row)
		a.audit(r, "edit", "raw_data", id, before, row.Data, "Simpan draft RAW")
		write(w, 200, map[string]bool{"ok": true})
		return
	}
	if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/publish") {
		if current(r).Role == "viewer" {
			write(w, 403, nil)
			return
		}
		if !row.Draft {
			write(w, 409, map[string]string{"error": "Hanya draft yang dapat diterbitkan"})
			return
		}
		var in map[string]any
		_ = json.Unmarshal([]byte(row.Data), &in)
		if strings.TrimSpace(row.Name) == "" || !validNIP(row.NIP) {
			write(w, 409, map[string]string{"error": "Draft belum dapat diterbitkan: nama atau NIP tidak valid"})
			return
		}
		var duplicate int64
		a.db.Model(&RawRecord{}).Where("n_ip = ? AND id <> ?", row.NIP, row.ID).Count(&duplicate)
		if duplicate > 0 {
			write(w, 409, map[string]string{"error": "Draft belum dapat diterbitkan: NIP terduplikasi di data RAW"})
			return
		}
		var lastRun ValidationRun
		if a.db.Order("id desc").First(&lastRun).Error != nil || row.UpdatedAt.After(lastRun.CreatedAt) {
			write(w, 409, map[string]string{"error": "Jalankan validasi ulang setelah perubahan draft sebelum menerbitkannya"})
			return
		}
		var blockers int64
		a.db.Model(&Finding{}).Where("n_ip = ? AND blocking = ? AND status = ?", row.NIP, true, "open").Count(&blockers)
		if blockers > 0 {
			write(w, 409, map[string]string{"error": "Draft belum dapat diterbitkan karena masih memiliki temuan penghambat. Perbaiki sumber dan jalankan validasi ulang."})
			return
		}
		var found Employee
		err := a.db.Where("n_ip = ?", row.NIP).First(&found).Error
		before := ""
		if err == nil {
			before = mustJSON(publicEmployee(found))
			found.Name = row.Name
			if v, ok := in["no"]; ok {
				found.No = int(num(v))
			}
			setString := func(key string, dst *string) {
				if v, ok := in[key]; ok {
					*dst = str(v)
				}
			}
			setString("position", &found.Position)
			setString("education", &found.Education)
			setString("assessmentHistory", &found.AssessmentHistory)
			setString("assessment", &found.Assessment)
			setString("performanceSource", &found.PerformanceSource)
			setString("certifications", &found.Certifications)
			setString("certStatus", &found.CertStatus)
			setString("note", &found.Note)
			setAny := func(key string, dst *any) {
				if v, ok := in[key]; ok {
					*dst = numberOrString(v)
				}
			}
			setAny("learningCount", &found.LearningCount)
			setAny("learningEligibleCount", &found.LearningEligibleCount)
			setAny("roleRangeCount", &found.RoleRangeCount)
			setAny("professionCount", &found.ProfessionCount)
			setAny("certCount", &found.CertCount)
			setAny("certEligibleCount", &found.CertEligibleCount)
			if sourceSheet := str(in["sourceSheet"]); sourceSheet != "" {
				found.SourceSheet = sourceSheet
			}
			if sourceRow := num(in["sourceRow"]); sourceRow > 0 {
				found.SourceRow = int(sourceRow)
			}
			var indicators map[string]any
			_ = json.Unmarshal([]byte(found.Indicators), &indicators)
			if indicators == nil {
				indicators = map[string]any{}
			}
			for _, key := range []string{"learningEligible", "roleRange", "professionCount", "assessment", "performance", "certificationEligible", "attendance", "disciplinary"} {
				if v, ok := in["indicator_"+key]; ok {
					if strings.TrimSpace(str(v)) == "" {
						indicators[key] = nil
					} else {
						indicators[key] = num(v)
					}
				}
			}
			if err := validateIndicatorValues(indicators); err != nil {
				write(w, 409, map[string]string{"error": err.Error()})
				return
			}
			found.Indicators = mustJSON(indicators)
			calculation := a.calculate(indicators)
			found.ScoringComplete = calculation["complete"] == true
			if found.ScoringComplete {
				found.K, found.S, found.A, found.Final = num(calculation["K"]), num(calculation["S"]), num(calculation["A"]), num(calculation["final"])
				found.Classification = str(calculation["classification"])
			} else {
				found.K, found.S, found.A, found.Final, found.Classification = 0, 0, 0, 0, ""
			}
			if a.db.Save(&found).Error != nil {
				write(w, 500, map[string]string{"error": "Pembaruan data pegawai gagal"})
				return
			}
			if found.ScoringComplete {
				a.saveScoringSnapshot(found)
			}
		} else {
			performanceSource := str(in["performanceSource"])
			if performanceSource == "" {
				performanceSource = str(in["performance"])
			}
			indicators := map[string]any{}
			for _, key := range []string{"learningEligible", "roleRange", "professionCount", "assessment", "performance", "certificationEligible", "attendance", "disciplinary"} {
				if v, ok := in["indicator_"+key]; ok && strings.TrimSpace(str(v)) != "" {
					indicators[key] = num(v)
				}
			}
			if err := validateIndicatorValues(indicators); err != nil {
				write(w, 409, map[string]string{"error": err.Error()})
				return
			}
			sourceSheet := str(in["sourceSheet"])
			if sourceSheet == "" {
				sourceSheet = "Databse KSA RAW"
			}
			found = Employee{SourceID: "raw-" + row.NIP, No: int(num(in["no"])), Name: row.Name, NIP: row.NIP, Position: str(in["position"]), Education: str(in["education"]), AssessmentHistory: str(in["assessmentHistory"]), Assessment: str(in["assessment"]), LearningCount: numberOrString(in["learningCount"]), LearningEligibleCount: numberOrString(in["learningEligibleCount"]), RoleRangeCount: numberOrString(in["roleRangeCount"]), ProfessionCount: numberOrString(in["professionCount"]), PerformanceSource: performanceSource, Certifications: str(in["certifications"]), CertStatus: str(in["certStatus"]), CertCount: numberOrString(in["certCount"]), CertEligibleCount: numberOrString(in["certEligibleCount"]), Note: str(in["note"]), Indicators: mustJSON(indicators), SourceSheet: sourceSheet, SourceRow: int(num(in["sourceRow"]))}
			calculation := a.calculate(indicators)
			if calculation["complete"] == true {
				found.ScoringComplete = true
				found.K, found.S, found.A, found.Final, found.Classification = num(calculation["K"]), num(calculation["S"]), num(calculation["A"]), num(calculation["final"]), str(calculation["classification"])
			}
			if err = a.db.Create(&found).Error; err != nil {
				write(w, 409, map[string]string{"error": "NIP sudah ada di master"})
				return
			}
		}
		row.Draft = false
		a.db.Save(&row)
		a.audit(r, "publish", "employee", strconv.Itoa(int(found.ID)), before, mustJSON(publicEmployee(found)), "Publikasi draft RAW")
		write(w, 200, publicEmployee(found))
		return
	}
	write(w, 405, nil)
}
func (a *App) rawCreate(w http.ResponseWriter, r *http.Request) {
	if current(r).Role == "viewer" {
		write(w, 403, nil)
		return
	}
	var in map[string]any
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in) != nil {
		write(w, 400, nil)
		return
	}
	nip := str(in["nip"])
	name := str(in["name"])
	if name == "" || !validNIP(nip) {
		write(w, 400, map[string]string{"error": "Nama wajib diisi dan format NIP tidak valid"})
		return
	}
	if nip != "" {
		var count int64
		a.db.Model(&RawRecord{}).Where("n_ip = ?", nip).Count(&count)
		if count > 0 {
			write(w, 409, map[string]string{"error": "NIP duplikat"})
			return
		}
	}
	row := RawRecord{NIP: nip, Name: name, Data: mustJSON(in), Draft: true}
	a.db.Create(&row)
	a.audit(r, "draft", "raw_data", strconv.Itoa(int(row.ID)), "", row.Data, "Draft raw data")
	write(w, 201, row)
}
func (a *App) upload(w http.ResponseWriter, r *http.Request) {
	if current(r).Role == "viewer" {
		write(w, 403, map[string]string{"error": "Akses impor ditolak"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		write(w, 413, map[string]string{"error": "Ukuran file maksimum 20 MB"})
		return
	}
	f, h, err := r.FormFile("file")
	if err != nil {
		write(w, 400, map[string]string{"error": "File wajib dipilih"})
		return
	}
	ext := strings.ToLower(filepath.Ext(h.Filename))
	defer f.Close()
	content, err := io.ReadAll(f)
	if err != nil {
		write(w, 400, map[string]string{"error": "Berkas tidak dapat dibaca"})
		return
	}
	records, sheets, selected, err := readUploadRows(content, ext, r.FormValue("sheet"))
	if err == nil && len(records) == 0 {
		err = fmt.Errorf("File tidak memiliki baris header")
	}
	if err != nil {
		write(w, 400, map[string]string{"error": err.Error()})
		return
	}
	firstDataRow := importFirstDataRow(selected, records[0])
	job := ImportJob{FileName: h.Filename, Status: "preview", Summary: mustJSON(map[string]any{"headers": records[0], "rows": records[1:], "sheet": selected, "firstDataRow": firstDataRow})}
	if err := a.db.Create(&job).Error; err != nil {
		write(w, 500, map[string]string{"error": "Gagal membuat import job"})
		return
	}
	for i, row := range records[1:] {
		a.db.Create(&ImportJobRow{ImportJobID: job.ID, RowNumber: i + firstDataRow, Data: mustJSON(row), ValidationStatus: "pending"})
	}
	write(w, 201, map[string]any{"id": job.ID, "headers": records[0], "rows": records[1:], "rowCount": len(records) - 1, "mapping": autoMap(records[0]), "sheets": sheets, "sheet": selected, "firstDataRow": firstDataRow})
}

func importFirstDataRow(sheet string, headers []string) int {
	if strings.EqualFold(strings.TrimSpace(sheet), "Databse KSA") && len(headers) > 19 && strings.HasPrefix(strings.ToLower(strings.TrimSpace(headers[19])), "indikator t") {
		return 3 // source sheet has grouped labels on rows 1 and 2
	}
	return 2
}
func readUploadRows(content []byte, ext, sheet string) ([][]string, []string, string, error) {
	if ext == ".csv" {
		rows, err := csv.NewReader(bytes.NewReader(content)).ReadAll()
		return rows, []string{"CSV"}, "CSV", err
	}
	if ext != ".xlsx" {
		return nil, nil, "", fmt.Errorf("Format harus XLSX atau CSV")
	}
	f, err := excelize.OpenReader(bytes.NewReader(content))
	if err != nil {
		return nil, nil, "", fmt.Errorf("Workbook XLSX tidak dapat dibaca")
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, nil, "", fmt.Errorf("Workbook tidak memiliki sheet")
	}
	selected := strings.TrimSpace(sheet)
	if selected == "" {
		for _, name := range sheets {
			if strings.EqualFold(strings.TrimSpace(name), "Databse KSA") {
				selected = name
				break
			}
		}
		if selected == "" {
			for _, name := range sheets {
				if strings.Contains(strings.ToLower(name), "raw") {
					selected = name
					break
				}
			}
		}
		if selected == "" {
			selected = sheets[0]
		}
	}
	found := false
	for _, name := range sheets {
		if name == selected {
			found = true
			break
		}
	}
	if !found {
		return nil, sheets, "", fmt.Errorf("Sheet %q tidak ditemukan", selected)
	}
	rows, err := f.GetRows(selected)
	if err == nil && strings.EqualFold(selected, "Databse KSA") && isKSAGroupedHeader(rows) {
		rows = normalizeKSAGroupedRows(rows)
	}
	return rows, sheets, selected, err
}
func isKSAGroupedHeader(rows [][]string) bool {
	return len(rows) > 2 && len(rows[1]) > 19 && strings.Contains(strings.ToLower(rows[1][19]), "pembelajaran eligible")
}
func normalizeKSAGroupedRows(rows [][]string) [][]string {
	width := len(rows[0])
	if len(rows[1]) > width {
		width = len(rows[1])
	}
	headers := make([]string, width)
	for col := 0; col < width; col++ {
		first, second := "", ""
		if col < len(rows[0]) {
			first = strings.TrimSpace(rows[0][col])
		}
		if col < len(rows[1]) {
			second = strings.TrimSpace(rows[1][col])
		}
		if col >= 19 && col <= 26 && second != "" {
			cell, _ := excelize.CoordinatesToCellName(col+1, 1)
			column := strings.TrimRight(cell, "0123456789")
			headers[col] = "Indikator " + column + " · " + second
		} else if first != "" {
			headers[col] = first
		} else {
			headers[col] = second
		}
	}
	result := [][]string{headers}
	for _, row := range rows[2:] {
		relevant := false
		for col := 0; col < len(row) && col < 17; col++ {
			if strings.TrimSpace(row[col]) != "" {
				relevant = true
				break
			}
		}
		if relevant {
			result = append(result, row)
		}
	}
	return result
}
func readRows(r io.Reader, ext string) ([][]string, error) {
	if ext == ".csv" {
		return csv.NewReader(r).ReadAll()
	}
	if ext != ".xlsx" {
		return nil, fmt.Errorf("Format harus XLSX atau CSV")
	}
	b, e := io.ReadAll(r)
	if e != nil {
		return nil, e
	}
	f, e := excelize.OpenReader(bytes.NewReader(b))
	if e != nil {
		return nil, fmt.Errorf("Workbook XLSX tidak dapat dibaca")
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("Workbook tidak memiliki sheet")
	}
	return f.GetRows(sheets[0])
}
func autoMap(headers []string) map[string]int {
	m := map[string]int{}
	for i, h := range headers {
		n := regexp.MustCompile(`[^a-z0-9]`).ReplaceAllString(strings.ToLower(h), "")
		put := func(key string) {
			if _, exists := m[key]; !exists {
				m[key] = i
			}
		}
		switch {
		case n == "no" || n == "nomor" || n == "nomorurut":
			put("no")
		case strings.HasPrefix(n, "indikator"):
			rest := strings.TrimPrefix(n, "indikator")
			key := ""
			switch {
			case strings.HasPrefix(rest, "aa"):
				key = "indicator_disciplinary"
			case strings.HasPrefix(rest, "t"):
				key = "indicator_learningEligible"
			case strings.HasPrefix(rest, "u"):
				key = "indicator_roleRange"
			case strings.HasPrefix(rest, "v"):
				key = "indicator_professionCount"
			case strings.HasPrefix(rest, "w"):
				key = "indicator_assessment"
			case strings.HasPrefix(rest, "x"):
				key = "indicator_performance"
			case strings.HasPrefix(rest, "y"):
				key = "indicator_certificationEligible"
			case strings.HasPrefix(rest, "z"):
				key = "indicator_attendance"
			}
			if key != "" {
				put(key)
			}
		case strings.Contains(n, "nama"):
			put("name")
		case n == "nip" || strings.Contains(n, "nomorindukpegawai"):
			put("nip")
		case n == "jabatan" || n == "posisi":
			put("position")
		case strings.Contains(n, "eligible") && strings.Contains(n, "pembelajaran"):
			put("learningEligibleCount")
		case !strings.Contains(n, "eligible") && (strings.Contains(n, "jumlahpembelajaran") || strings.Contains(n, "jumlahriwayatpendidikan")):
			put("learningCount")
		case !strings.Contains(n, "eligible") && strings.Contains(n, "jumlah") && strings.Contains(n, "pendidikan"):
			put("learningCount")
		case strings.Contains(n, "pendidikan"):
			put("education")
		case strings.Contains(n, "riwayat") && strings.Contains(n, "asses"):
			put("assessmentHistory")
		case strings.Contains(n, "rekomendasi") && strings.Contains(n, "asses"):
			put("assessment")
		case strings.Contains(n, "hasil") && (strings.Contains(n, "asses") || strings.Contains(n, "ases")):
			put("assessment")
		case strings.Contains(n, "jumlah") && strings.Contains(n, "profesi"):
			put("professionCount")
		case strings.Contains(n, "ragam") && strings.Contains(n, "jabatan"):
			put("roleRangeCount")
		case strings.Contains(n, "ragam") && strings.Contains(n, "profesi"):
			put("professionCount")
		case strings.Contains(n, "sertifikasi") && strings.Contains(n, "eligible"):
			put("certEligibleCount")
		case strings.Contains(n, "status") && strings.Contains(n, "sertifikasi"):
			put("certStatus")
		case strings.Contains(n, "jumlah") && strings.Contains(n, "sertifikasi"):
			put("certCount")
		case strings.Contains(n, "sertifikasi"):
			put("certifications")
		case strings.Contains(n, "kinerja"):
			put("performanceSource")
		case strings.Contains(n, "catatan"):
			put("note")
		case strings.Contains(n, "keterangan"):
			put("note")
		}
	}
	return m
}
func (a *App) importRoute(w http.ResponseWriter, r *http.Request, id string) {
	parts := strings.Split(id, "/")
	jobID := parts[0]
	if len(parts) > 1 && parts[1] == "preview" {
		var j ImportJob
		if a.db.First(&j, jobID).Error != nil {
			http.NotFound(w, r)
			return
		}
		write(w, 200, map[string]any{"id": j.ID, "status": j.Status, "summary": json.RawMessage(j.Summary)})
		return
	}
	if len(parts) > 1 && parts[1] == "report" && r.Method == http.MethodGet {
		var j ImportJob
		if a.db.First(&j, jobID).Error != nil {
			http.NotFound(w, r)
			return
		}
		var rows []ImportJobRow
		a.db.Where("import_job_id = ?", j.ID).Order("row_number").Find(&rows)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=import-report-%s.csv", jobID))
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"Baris", "Status", "Kesalahan", "Data"})
		for _, row := range rows {
			_ = cw.Write([]string{csvCell(row.RowNumber), csvCell(row.ValidationStatus), csvCell(row.Error), csvCell(row.Data)})
		}
		cw.Flush()
		return
	}
	if len(parts) > 1 && parts[1] == "validate" {
		var j ImportJob
		if a.db.First(&j, jobID).Error != nil {
			http.NotFound(w, r)
			return
		}
		var stored struct {
			Rows         [][]string `json:"rows"`
			Headers      []string   `json:"headers"`
			Sheet        string     `json:"sheet"`
			FirstDataRow int        `json:"firstDataRow"`
		}
		_ = json.Unmarshal([]byte(j.Summary), &stored)
		var in struct {
			Mapping    map[string]int `json:"mapping"`
			Mode       string         `json:"mode"`
			PeriodYear int            `json:"periodYear"`
			Semester   int            `json:"semester"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			write(w, 400, map[string]string{"error": "Body validasi tidak valid"})
			return
		}
		if in.Mode != "insert" && in.Mode != "update" {
			write(w, 400, map[string]string{"error": "Mode impor tidak valid"})
			return
		}
		if err := validateAssessmentPeriod(in.PeriodYear, in.Semester); err != nil {
			write(w, 400, map[string]string{"error": err.Error()})
			return
		}
		nameColumn, hasName := in.Mapping["name"]
		nipColumn, hasNIP := in.Mapping["nip"]
		if !hasName || !hasNIP || nameColumn < 0 || nipColumn < 0 || nameColumn >= len(stored.Headers) || nipColumn >= len(stored.Headers) {
			write(w, 400, map[string]string{"error": "Pemetaan nama dan NIP wajib"})
			return
		}
		rows := []map[string]any{}
		seen := map[string]bool{}
		valid := 0
		for i, row := range stored.Rows {
			firstDataRow := stored.FirstDataRow
			if firstDataRow < 2 {
				firstDataRow = importFirstDataRow(stored.Sheet, stored.Headers)
			}
			item := map[string]any{"row": i + firstDataRow, "status": "valid"}
			ni, hasN := in.Mapping["nip"]
			nameIndex, hasName := in.Mapping["name"]
			nip := ""
			name := ""
			if hasN && ni < len(row) {
				nip = strings.TrimSpace(row[ni])
			}
			if hasName && nameIndex < len(row) {
				name = strings.TrimSpace(row[nameIndex])
			}
			if name == "" {
				item["status"] = "Nama kosong"
			} else if !validNIP(nip) {
				item["status"] = "NIP kosong/tidak valid"
			} else if seen[nip] {
				item["status"] = "Duplikat di file"
			} else {
				seen[nip] = true
				var count int64
				a.db.Model(&Employee{}).Where("n_ip = ?", nip).Count(&count)
				if count > 0 && in.Mode != "update" {
					item["status"] = "NIP sudah ada"
				} else {
					valid++
				}
			}
			if str(item["status"]) == "valid" {
				for key, column := range in.Mapping {
					if !strings.HasPrefix(key, "indicator_") || column < 0 || column >= len(row) || strings.TrimSpace(row[column]) == "" {
						continue
					}
					value, err := strconv.ParseFloat(strings.TrimSpace(row[column]), 64)
					max := indicatorMaximum(key)
					if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > max {
						item["status"] = fmt.Sprintf("Indikator %s harus angka 0–%g", strings.TrimPrefix(key, "indicator_"), max)
						valid--
						break
					}
				}
			}
			rows = append(rows, item)
			var jobRow ImportJobRow
			if a.db.Where("import_job_id = ? AND row_number = ?", j.ID, i+firstDataRow).First(&jobRow).Error == nil {
				jobRow.ValidationStatus = str(item["status"])
				jobRow.Error = ""
				if jobRow.ValidationStatus != "valid" {
					jobRow.Error = jobRow.ValidationStatus
				}
				a.db.Save(&jobRow)
			}
		}
		storedMap := map[string]any{"headers": stored.Headers, "rows": stored.Rows, "sheet": stored.Sheet, "firstDataRow": stored.FirstDataRow, "validation": rows, "mapping": in.Mapping, "mode": in.Mode, "periodYear": in.PeriodYear, "semester": in.Semester}
		j.Summary = mustJSON(storedMap)
		j.Status = "validated"
		a.db.Save(&j)
		write(w, 200, map[string]any{"rows": rows, "valid": valid, "total": len(rows)})
		return
	}
	if len(parts) > 1 && parts[1] == "commit" {
		if current(r).Role == "viewer" {
			write(w, 403, nil)
			return
		}
		var j ImportJob
		if a.db.First(&j, jobID).Error != nil {
			http.NotFound(w, r)
			return
		}
		if j.Status != "validated" {
			write(w, 409, map[string]string{"error": "Validasi wajib dijalankan sebelum commit"})
			return
		}
		var stored struct {
			Rows         [][]string       `json:"rows"`
			Headers      []string         `json:"headers"`
			Validation   []map[string]any `json:"validation"`
			Mapping      map[string]int   `json:"mapping"`
			Mode         string           `json:"mode"`
			Sheet        string           `json:"sheet"`
			FirstDataRow int              `json:"firstDataRow"`
			PeriodYear   int              `json:"periodYear"`
			Semester     int              `json:"semester"`
		}
		_ = json.Unmarshal([]byte(j.Summary), &stored)
		var p struct {
			Mapping    map[string]int `json:"mapping"`
			Mode       string         `json:"mode"`
			PeriodYear int            `json:"periodYear"`
			Semester   int            `json:"semester"`
		}
		if json.NewDecoder(r.Body).Decode(&p) != nil || (p.Mode != "insert" && p.Mode != "update") || validateAssessmentPeriod(p.PeriodYear, p.Semester) != nil {
			write(w, 400, map[string]string{"error": "Pilihan impor tidak valid"})
			return
		}
		if p.Mode != stored.Mode || p.PeriodYear != stored.PeriodYear || p.Semester != stored.Semester || mustJSON(p.Mapping) != mustJSON(stored.Mapping) {
			write(w, 409, map[string]string{"error": "Pemetaan, periode, atau mode berubah; jalankan validasi kembali"})
			return
		}
		if len(stored.Validation) != len(stored.Rows) {
			write(w, 409, map[string]string{"error": "Laporan validasi tidak lengkap; jalankan validasi kembali"})
			return
		}
		for _, result := range stored.Validation {
			if str(result["status"]) != "valid" {
				write(w, 409, map[string]string{"error": "Semua baris wajib lolos validasi sebelum impor dapat disimpan"})
				return
			}
		}
		pRows := stored.Rows
		firstDataRow := stored.FirstDataRow
		if firstDataRow < 2 {
			firstDataRow = importFirstDataRow(stored.Sheet, stored.Headers)
		}
		if _, ok := p.Mapping["name"]; !ok {
			write(w, 400, map[string]string{"error": "Pemetaan nama wajib"})
			return
		}
		if _, ok := p.Mapping["nip"]; !ok {
			write(w, 400, map[string]string{"error": "Pemetaan NIP wajib"})
			return
		}
		tx := a.db.Begin()
		inserted, updated, failed := 0, 0, 0
		var period AssessmentPeriod
		periodKey := ""
		criteriaVersion := 0
		if p.PeriodYear > 0 {
			periodKey = fmt.Sprintf("%d-S%d", p.PeriodYear, p.Semester)
			var criteria Criteria
			if tx.Where("active = ?", true).First(&criteria).Error != nil {
				tx.Rollback()
				write(w, 409, map[string]string{"error": "Kriteria KSA aktif tidak tersedia"})
				return
			}
			criteriaVersion = criteria.Version
			if tx.Where("key = ?", periodKey).First(&period).Error == gorm.ErrRecordNotFound {
				period = AssessmentPeriod{Key: periodKey, Year: p.PeriodYear, Semester: p.Semester, Label: fmt.Sprintf("%d · Semester %d", p.PeriodYear, p.Semester), Status: "recorded", SourceFile: j.FileName, CriteriaVersion: criteriaVersion, CreatedBy: current(r).Username}
				if tx.Create(&period).Error != nil {
					tx.Rollback()
					write(w, 409, map[string]string{"error": "Periode tidak dapat dibuat"})
					return
				}
			} else if period.CriteriaVersion != criteriaVersion {
				tx.Rollback()
				write(w, 409, map[string]string{"error": fmt.Sprintf("Periode %s memakai kriteria versi %d. Buat periode baru agar hasil lintas versi tidak tercampur.", period.Key, period.CriteriaVersion)})
				return
			} else {
				period.SourceFile = j.FileName
				period.UpdatedAt = time.Now()
				tx.Save(&period)
			}
		}
		for rowIndex, row := range pRows {
			if rowIndex >= len(stored.Validation) || str(stored.Validation[rowIndex]["status"]) != "valid" {
				failed++
				continue
			}
			get := func(k string) string {
				i, ok := p.Mapping[k]
				if !ok || i < 0 || i >= len(row) {
					return ""
				}
				return strings.TrimSpace(row[i])
			}
			getAny := func(k string) any {
				value := get(k)
				if value == "" {
					return nil
				}
				return numberOrString(value)
			}
			nip, name := get("nip"), get("name")
			if nip == "" || name == "" {
				failed++
				continue
			}
			indicators := map[string]any{}
			for _, pair := range [][2]string{{"learningEligible", "indicator_learningEligible"}, {"roleRange", "indicator_roleRange"}, {"professionCount", "indicator_professionCount"}, {"assessment", "indicator_assessment"}, {"performance", "indicator_performance"}, {"certificationEligible", "indicator_certificationEligible"}, {"attendance", "indicator_attendance"}, {"disciplinary", "indicator_disciplinary"}} {
				if value := get(pair[1]); value != "" {
					indicators[pair[0]] = numberOrString(value)
				} else {
					indicators[pair[0]] = nil
				}
			}
			input := employeeInput{No: int(num(getAny("no"))), Name: name, NIP: nip, Position: get("position"), Education: get("education"), AssessmentHistory: get("assessmentHistory"), Assessment: get("assessment"), LearningCount: getAny("learningCount"), LearningEligibleCount: getAny("learningEligibleCount"), RoleRangeCount: getAny("roleRangeCount"), ProfessionCount: getAny("professionCount"), PerformanceSource: get("performanceSource"), Certifications: get("certifications"), CertStatus: get("certStatus"), CertCount: getAny("certCount"), CertEligibleCount: getAny("certEligibleCount"), Note: get("note"), Indicators: indicators}
			var employee Employee
			err := tx.Where("n_ip = ?", nip).First(&employee).Error
			if err == nil && p.Mode != "update" {
				failed++
				continue
			}
			if err != nil {
				employee = Employee{SourceID: "import:" + nip}
				inserted++
			} else {
				updated++
			}
			applyEmployeeInput(&employee, input)
			employee.SourceSheet = stored.Sheet
			employee.SourceRow = firstDataRow + rowIndex
			calc := a.calculate(employeeIndicators(employee))
			if calc["complete"] == true {
				employee.ScoringComplete = true
				employee.K = num(calc["K"])
				employee.S = num(calc["S"])
				employee.A = num(calc["A"])
				employee.Final = num(calc["final"])
				employee.Classification = str(calc["classification"])
			} else {
				employee.ScoringComplete = false
				employee.K = 0
				employee.S = 0
				employee.A = 0
				employee.Final = 0
				employee.Classification = ""
			}
			if employee.ID == 0 {
				if tx.Create(&employee).Error != nil {
					tx.Rollback()
					write(w, 409, map[string]string{"error": "Impor dibatalkan: NIP sudah ada atau data tidak valid"})
					return
				}
			} else if tx.Save(&employee).Error != nil {
				tx.Rollback()
				write(w, 500, map[string]string{"error": "Impor dibatalkan karena gagal menyimpan database"})
				return
			}
			if employee.ScoringComplete {
				var criteria Criteria
				tx.Where("active = ?", true).First(&criteria)
				tx.Create(&ScoringSnapshot{EmployeeID: employee.ID, NIP: employee.NIP, CriteriaVersion: criteria.Version, K: employee.K, S: employee.S, A: employee.A, Final: employee.Final, Classification: employee.Classification, Inputs: employee.Indicators})
			}
			if period.ID > 0 {
				var previous PeriodAssessment
				periodAssessment := PeriodAssessment{PeriodID: period.ID, EmployeeID: employee.ID, NIP: employee.NIP, Name: employee.Name, CriteriaVersion: criteriaVersion, K: employee.K, S: employee.S, A: employee.A, Final: employee.Final, Classification: employee.Classification, ScoringComplete: employee.ScoringComplete, Assessment: employee.Assessment, PerformanceRates: mustJSON(parsePerformanceRatings(employee.PerformanceSource)), Indicators: employee.Indicators}
				if tx.Where("period_id = ? AND employee_id = ?", period.ID, employee.ID).First(&previous).Error == nil {
					periodAssessment.ID = previous.ID
					periodAssessment.CreatedAt = previous.CreatedAt
					if tx.Save(&periodAssessment).Error != nil {
						tx.Rollback()
						write(w, 500, map[string]string{"error": "Gagal memperbarui snapshot periode"})
						return
					}
				} else if tx.Create(&periodAssessment).Error != nil {
					tx.Rollback()
					write(w, 500, map[string]string{"error": "Gagal menyimpan snapshot periode"})
					return
				}
			}
			data := mustJSON(rawDataFromEmployee(employee))
			var raw RawRecord
			if tx.Where("n_ip = ?", nip).First(&raw).Error == nil {
				raw.Name = name
				raw.Data = data
				raw.Draft = false
				tx.Save(&raw)
			} else {
				tx.Create(&RawRecord{NIP: nip, Name: name, Data: data, Draft: false})
			}
		}
		if failed > 0 && inserted == 0 && updated == 0 {
			tx.Rollback()
			write(w, 400, map[string]any{"error": "Tidak ada baris yang dapat diimpor", "failed": failed})
			return
		}
		if err := tx.Commit().Error; err != nil {
			write(w, 500, map[string]string{"error": "Impor gagal; perubahan tidak tersimpan"})
			return
		}
		j.Status = "committed"
		j.Summary = mustJSON(map[string]any{"inserted": inserted, "updated": updated, "failed": failed, "period": periodKey, "headers": []string{"inserted", "updated", "failed"}, "rows": [][]int{{inserted, updated, failed}}})
		a.db.Save(&j)
		a.audit(r, "import_commit", "employee", jobID, "", j.Summary, "Impor diperbarui langsung di database pegawai")
		write(w, 200, map[string]any{"inserted": inserted, "updated": updated, "failed": failed, "period": periodKey})
		return
	}
	http.NotFound(w, r)
}
func (a *App) findings(w http.ResponseWriter, r *http.Request) {
	var rows []Finding
	a.db.Order("id desc").Find(&rows)
	write(w, 200, map[string]any{"data": rows})
}
func (a *App) runValidation(w http.ResponseWriter, r *http.Request) {
	if current(r).Role == "viewer" {
		write(w, 403, map[string]string{"error": "Akses validasi ditolak"})
		return
	}
	var employees []Employee
	a.db.Find(&employees)
	active := map[string]bool{}
	created := 0
	add := func(nip, sheet, field, source, compare, kind, severity string, blocking bool) {
		identity := mustJSON([]string{nip, sheet, field, source, compare, kind})
		active[identity] = true
		var finding Finding
		err := a.db.Where("n_ip = ? AND source_sheet = ? AND field = ? AND source_value = ? AND compare_value = ? AND kind = ?", nip, sheet, field, source, compare, kind).
			Where("status IN ?", []string{"open", "waived"}).Order("id desc").First(&finding).Error
		if err == nil {
			if finding.NIP != nip || finding.Severity != severity || finding.Blocking != blocking {
				finding.NIP, finding.Severity, finding.Blocking = nip, severity, blocking
				a.db.Save(&finding)
			}
			return
		}
		finding = Finding{NIP: nip, SourceSheet: sheet, Field: field, SourceValue: source, CompareValue: compare, Kind: kind, Severity: severity, Blocking: blocking, Status: "open"}
		if a.db.Create(&finding).Error == nil {
			created++
		}
	}
	seen := map[string]bool{}
	for _, e := range employees {
		if !validNIP(e.NIP) {
			add(e.NIP, e.SourceSheet, "NIP", e.NIP, "NIP wajib dan format harus valid", "NIP tidak valid", "critical", true)
		} else if seen[e.NIP] {
			add(e.NIP, e.SourceSheet, "NIP", e.NIP, "NIP pegawai lain", "Duplikat", "critical", true)
		}
		if validNIP(e.NIP) {
			seen[e.NIP] = true
		}
		if strings.TrimSpace(e.Name) == "" {
			add(e.NIP, e.SourceSheet, "Nama pegawai", "Kosong", "Nama wajib diisi", "Data wajib kosong", "critical", true)
		}
		var indicators map[string]any
		_ = json.Unmarshal([]byte(e.Indicators), &indicators)
		calculated := a.calculate(indicators)
		if calculated["complete"] != true {
			add(e.NIP, e.SourceSheet, "Indikator scoring", "Tidak ada angka pada satu atau lebih komponen KSA", "AVERAGE tidak dapat dihitung untuk komponen", "Komponen skor belum tersedia", "review", false)
		} else if math.Abs(num(calculated["final"])-e.Final) > 1e-8 {
			add(e.NIP, e.SourceSheet, "Nilai akhir", fmt.Sprint(e.Final), fmt.Sprint(calculated["final"]), "Formula tidak konsisten", "critical", true)
		}
	}
	var rawRecords []RawRecord
	a.db.Find(&rawRecords)
	seenRaw := map[string]bool{}
	for _, raw := range rawRecords {
		if !validNIP(raw.NIP) {
			add(raw.NIP, "Databse KSA RAW", "NIP", raw.NIP, "NIP wajib dan format harus valid", "NIP RAW tidak valid", "critical", true)
		} else if seenRaw[raw.NIP] {
			add(raw.NIP, "Databse KSA RAW", "NIP", raw.NIP, "Satu baris RAW per NIP", "NIP RAW terduplikasi", "critical", true)
		}
		if validNIP(raw.NIP) {
			seenRaw[raw.NIP] = true
		}
		if strings.TrimSpace(raw.Name) == "" {
			add(raw.NIP, "Databse KSA RAW", "Nama pegawai", "Kosong", "Nama wajib diisi", "Nama RAW kosong", "critical", true)
		}
	}
	rawByNIP := map[string][]any{}
	for _, row := range sourceRows(a.source["raw"]) {
		if len(row) > 2 {
			rawByNIP[fmt.Sprint(row[2])] = row
		}
	}
	compByNIP := map[string][]any{}
	for _, row := range sourceRows(a.source["comparison"]) {
		if len(row) > 2 {
			compByNIP[fmt.Sprint(row[2])] = row
		}
	}
	compCols := map[int]string{7: "assessment", 9: "learningEligible", 11: "roleRange", 13: "professionCount", 15: "performance", 18: "certificationEligible"}
	for _, e := range employees {
		if e.SourceSheet != "Databse KSA" {
			continue
		}
		if raw, ok := rawByNIP[e.NIP]; !ok {
			add(e.NIP, "Databse KSA", "NIP", e.NIP, "Tidak ditemukan di sheet RAW", "Sumber wajib tidak ditemukan", "major", true)
		} else if len(raw) > 1 && fmt.Sprint(raw[1]) != e.Name {
			add(e.NIP, "Databse KSA RAW", "Nama pegawai", fmt.Sprint(raw[1]), e.Name, "Nama berbeda", "major", true)
		}
		if comp, ok := compByNIP[e.NIP]; !ok {
			add(e.NIP, "Sheet Komparasi Scoring", "NIP", e.NIP, "Tidak ditemukan di sheet komparasi", "Sumber wajib tidak ditemukan", "major", true)
		} else {
			var indicators map[string]any
			_ = json.Unmarshal([]byte(e.Indicators), &indicators)
			for col, key := range compCols {
				if col < len(comp) {
					left, ok1 := comp[col].(float64)
					right, ok2 := indicators[key].(float64)
					if ok1 && ok2 && math.Abs(left-right) > 1e-8 {
						add(e.NIP, "Sheet Komparasi Scoring", key, fmt.Sprint(left), fmt.Sprint(right), "Nilai berbeda", "major", true)
					}
				}
			}
		}
	}
	var openFindings []Finding
	a.db.Where("status IN ?", []string{"open", "waived"}).Find(&openFindings)
	resolved := 0
	for _, finding := range openFindings {
		identity := mustJSON([]string{finding.NIP, finding.SourceSheet, finding.Field, finding.SourceValue, finding.CompareValue, finding.Kind})
		if !active[identity] {
			wasWaived := finding.Status == "waived"
			before := mustJSON(finding)
			finding.Status = "resolved"
			if wasWaived {
				finding.Note = "Kondisi tidak lagi ditemukan; dispensasi tidak lagi diperlukan."
			} else {
				finding.Note = "Sumber telah diperbaiki; temuan ditutup pada validasi ulang."
			}
			a.db.Save(&finding)
			a.audit(r, "auto_resolve", "finding", strconv.Itoa(int(finding.ID)), before, mustJSON(finding), finding.Note)
			resolved++
		}
	}
	var blocking, warnings, waived int64
	a.db.Model(&Finding{}).Where("status = ? AND blocking = ?", "open", true).Count(&blocking)
	a.db.Model(&Finding{}).Where("status = ? AND blocking = ?", "open", false).Count(&warnings)
	a.db.Model(&Finding{}).Where("status = ?", "waived").Count(&waived)
	summary := mustJSON(map[string]int64{"blocking": blocking, "warnings": warnings, "waived": waived})
	a.db.Create(&ValidationRun{Actor: current(r).Username, Summary: summary})
	a.audit(r, "validation", "", "", "", summary, "Validasi ulang sumber, NIP, dan formula")
	write(w, 200, map[string]any{"findingsCreated": created, "findingsResolved": resolved, "blocking": blocking, "warnings": warnings, "waived": waived, "canPublish": blocking == 0})
}
func sourceRows(v any) [][]any {
	items := []map[string]any{}
	switch rows := v.(type) {
	case []map[string]any:
		items = rows
	case []any:
		for _, row := range rows {
			if item, ok := row.(map[string]any); ok {
				items = append(items, item)
			}
		}
	}
	rows := make([][]any, 0, len(items))
	for _, item := range items {
		row, _ := item["values"].([]any)
		if row != nil {
			rows = append(rows, row)
		}
	}
	return rows
}
func (a *App) updateFinding(w http.ResponseWriter, r *http.Request, id string) {
	if current(r).Role == "viewer" {
		write(w, 403, map[string]string{"error": "Akses penyelesaian temuan ditolak"})
		return
	}
	var f Finding
	if a.db.First(&f, id).Error != nil {
		http.NotFound(w, r)
		return
	}
	var p struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&p) != nil {
		write(w, 400, map[string]string{"error": "Permintaan tidak valid"})
		return
	}
	if p.Status == "resolved" || p.Status == "open" {
		write(w, 409, map[string]string{"error": "Status hanya dapat berubah setelah validasi ulang menemukan sumber sudah benar"})
		return
	}
	if p.Status != "waived" || current(r).Role != "administrator" || !f.Blocking {
		write(w, 403, map[string]string{"error": "Dispensasi hanya dapat diberikan administrator untuk temuan penghambat"})
		return
	}
	p.Note = strings.TrimSpace(p.Note)
	if len([]rune(p.Note)) < 12 || len([]rune(p.Note)) > 500 {
		write(w, 400, map[string]string{"error": "Alasan dispensasi wajib 12–500 karakter"})
		return
	}
	if f.Status != "open" {
		write(w, 409, map[string]string{"error": "Hanya temuan aktif yang dapat diberi dispensasi"})
		return
	}
	before := mustJSON(f)
	f.Status, f.Note = "waived", p.Note
	if a.db.Save(&f).Error != nil {
		write(w, 500, map[string]string{"error": "Dispensasi tidak dapat disimpan"})
		return
	}
	a.audit(r, "waive", "finding", id, before, mustJSON(f), p.Note)
	write(w, 200, f)
}
func (a *App) audit(r *http.Request, action, entity, id, before, after, reason string) {
	u := current(r)
	a.db.Create(&AuditLog{Actor: u.Username, Action: action, Entity: entity, EntityID: id, Before: before, After: after, Reason: reason})
}
func mustJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
func csvCell(value any) string {
	s := fmt.Sprint(value)
	if _, isString := value.(string); isString {
		trimmed := strings.TrimLeft(s, " \t\r\n")
		if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
			return "'" + s
		}
	}
	return s
}
