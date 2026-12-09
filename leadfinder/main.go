// Lead Finder: home health & hospice leads from the CMS NPI Registry.
// One program for the Mac app, the Windows app and the command line.
//
//	Lead Finder                     start (or reopen) the search page in the browser
//	Lead Finder --states RI VT ...  command-line mode: write a CSV (see cliMain)
//
// Double-clicking runs a quick launcher. If a helper is already running it just reopens
// the page; otherwise it starts the helper ("--serve") in the background and exits.
// The helper serves ui.html on 127.0.0.1 only and quits a few minutes after the
// browser tab is closed.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

//go:embed ui.html
var uiHTML []byte

const (
	apiURL         = "https://npiregistry.cms.hhs.gov/api/"
	pageSize       = 200
	maxSkip        = 1000
	workers        = 6
	idleQuit       = 180 * time.Second
	firstLoadGrace = 180 * time.Second
	defaultNewDays = 365
)

type segment struct {
	search string
	codes  map[string]string
}

var segments = map[string]segment{
	"homehealth": {"Home Health", map[string]string{"251E00000X": "Home Health"}},
	"hospice": {"Hospice", map[string]string{"251G00000X": "Hospice (Community Based)",
		"315D00000X": "Hospice (Inpatient)"}},
}

var allStates = strings.Fields("AL AK AZ AR CA CO CT DE DC FL GA HI ID IL IN IA KS KY LA ME MD MA MI MN MS MO MT NE " +
	"NV NH NJ NM NY NC ND OH OK OR PA RI SC SD TN TX UT VT VA WA WV WI WY PR GU VI")

var calls int64 // running count of API requests

// ---------------------------------------------------------------- NPI API

type address struct {
	Address1  string `json:"address_1"`
	Address2  string `json:"address_2"`
	Purpose   string `json:"address_purpose"`
	City      string `json:"city"`
	State     string `json:"state"`
	Postal    string `json:"postal_code"`
	Telephone string `json:"telephone_number"`
	Fax       string `json:"fax_number"`
}

type taxonomy struct {
	Code    string `json:"code"`
	Desc    string `json:"desc"`
	Primary bool   `json:"primary"`
}

type record struct {
	Number    any              `json:"number"`
	Addresses []address        `json:"addresses"`
	Basic     map[string]any   `json:"basic"`
	Taxes     []taxonomy       `json:"taxonomies"`
	Other     []map[string]any `json:"other_names"`
}

func (r *record) npi() string { return fmt.Sprint(r.Number) }

func (r *record) b(k string) string {
	if v, ok := r.Basic[k]; ok && v != nil {
		return fmt.Sprint(v)
	}
	return ""
}

var client = &http.Client{Timeout: 60 * time.Second}

func call(params map[string]string) []record {
	q := url.Values{"version": {"2.1"}, "enumeration_type": {"NPI-2"}, "limit": {strconv.Itoa(pageSize)}}
	for k, v := range params {
		q.Set(k, v)
	}
	u := apiURL + "?" + q.Encode()
	atomic.AddInt64(&calls, 1)
	var lastErr error
	for i := 0; i < 4; i++ {
		req, _ := http.NewRequest("GET", u, nil)
		req.Header.Set("User-Agent", "npi-leads-script/1.0")
		resp, err := client.Do(req)
		if err == nil {
			var d struct {
				Errors  json.RawMessage `json:"Errors"`
				Results []record        `json:"results"`
			}
			dec := json.NewDecoder(resp.Body)
			dec.UseNumber() // keep phone numbers / NPIs exact
			err = dec.Decode(&d)
			resp.Body.Close()
			if err == nil {
				if len(d.Errors) > 0 && string(d.Errors) != "null" {
					return nil
				}
				return d.Results
			}
		}
		lastErr = err
		time.Sleep(time.Duration(1<<i) * time.Second)
	}
	fmt.Fprintf(os.Stderr, "  ! giving up on %v: %v\n", params, lastErr)
	return nil
}

func fetchSlice(params map[string]string) ([]record, bool) {
	var rows []record
	for skip := 0; skip <= maxSkip; skip += pageSize {
		p := map[string]string{"skip": strconv.Itoa(skip)}
		for k, v := range params {
			p[k] = v
		}
		page := call(p)
		rows = append(rows, page...)
		if len(page) < pageSize {
			return rows, false
		}
	}
	return rows, true
}

// fetchAll splits by ZIP prefix whenever a query hits the API's 1,200-row cap:
// state -> 00..99 (in parallel) -> one more digit at a time (serially).
func fetchAll(base map[string]string, prefix string, parallel bool) []record {
	params := map[string]string{}
	for k, v := range base {
		params[k] = v
	}
	if prefix != "" {
		params["postal_code"] = prefix + "*"
	}
	rows, capped := fetchSlice(params)
	if !capped {
		return rows
	}
	if len(prefix) >= 5 {
		fmt.Fprintf(os.Stderr, "  ! %v ZIP %s still capped; some rows may be missing\n", base, prefix)
		return rows
	}
	var children []string
	if prefix == "" {
		for n := 0; n < 100; n++ {
			children = append(children, fmt.Sprintf("%02d", n))
		}
	} else {
		for n := 0; n < 10; n++ {
			children = append(children, prefix+strconv.Itoa(n))
		}
	}
	results := make([][]record, len(children))
	if parallel {
		var wg sync.WaitGroup
		sem := make(chan struct{}, workers)
		for i, c := range children {
			wg.Add(1)
			sem <- struct{}{}
			go func(i int, c string) {
				defer wg.Done()
				results[i] = fetchAll(base, c, false)
				<-sem
			}(i, c)
		}
		wg.Wait()
	} else {
		for i, c := range children {
			results[i] = fetchAll(base, c, false)
		}
	}
	var out []record
	for _, r := range results {
		out = append(out, r...)
	}
	return out
}

// ---------------------------------------------------------------- normal capitals

var keepUpper = set("LLC PLLC LLP LP PC PA DBA AKA USA US II III IV VI VII VIII IX NE NW SE SW PO RN LPN CNA HHA DME HME " +
	"ICU ALF SNF MSW MD NP PT OT ABA CEO COO CFO VP " +
	"AK AZ AR CA DC IA IL KS KY MI MN NC ND NH NJ NM NV NY RI SC SD TN TX UT VA VT WA WI WV WY")
var small = set("of and the at in for on by to a an de la del")
var street = set("ST DR RD CT LN PL SQ BLVD PKWY HWY FWY STE APT BLDG FL FLR RM TRL CTR JR SR MR MRS MS DPT XING TPKE " +
	"RT RTE MT MTN PLZ LTD WM HTS")
var ordinalRe = regexp.MustCompile(`^\d+(st|nd|rd|th)$`)
var webRe = regexp.MustCompile(`\.(COM|NET|ORG|US|CARE|HEALTH)$`)

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

func isAlpha(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

func niceWord(w string, first bool) string {
	if w == "" {
		return w
	}
	core := strings.Trim(w, ".,()#")
	up := strings.ToUpper(core)
	if core != "" && core[0] >= '0' && core[0] <= '9' {
		if ordinalRe.MatchString(strings.ToLower(core)) {
			return strings.ToLower(w)
		}
		return strings.ToUpper(w)
	}
	if webRe.MatchString(up) {
		return strings.ToLower(w)
	}
	if keepUpper[up] || strings.Contains(strings.Trim(core, "."), ".") {
		return strings.ToUpper(w)
	}
	if !first && small[strings.ToLower(core)] {
		return strings.ToLower(w)
	}
	if !street[up] && isAlpha(core) && len([]rune(core)) <= 4 && !strings.ContainsAny(up, "AEIOUY") {
		return strings.ToUpper(w)
	}
	out := []rune(strings.ToLower(w))
	for i, c := range out {
		if unicode.IsLetter(c) {
			out[i] = unicode.ToUpper(c)
			break
		}
	}
	if len(out) > 3 && out[0] == 'M' && out[1] == 'c' {
		out[2] = unicode.ToUpper(out[2])
	}
	if len(out) > 3 && out[1] == '\'' && unicode.IsLetter(out[0]) {
		out[2] = unicode.ToUpper(out[2])
	}
	return string(out)
}

func isAllUpper(s string) bool {
	cased := false
	for _, r := range s {
		if unicode.IsLower(r) {
			return false
		}
		if unicode.IsUpper(r) {
			cased = true
		}
	}
	return cased
}

// nice turns CAPITALS into normal capitals; mixed-case text is left alone.
func nice(text string) string {
	if text == "" || !isAllUpper(text) {
		return text
	}
	words := strings.Fields(text)
	for i, w := range words {
		var b strings.Builder
		part, j := "", 0
		flush := func() {
			b.WriteString(niceWord(part, i == 0 || j > 0))
			part = ""
			j++
		}
		for _, c := range w {
			if c == '-' || c == '/' {
				flush()
				b.WriteRune(c)
			} else {
				part += string(c)
			}
		}
		flush()
		words[i] = b.String()
	}
	return strings.Join(words, " ")
}

// ---------------------------------------------------------------- rows

type Lead struct {
	LeadScore        int    `json:"lead_score"`
	Segment          string `json:"segment"`
	PrimaryTaxonomy  string `json:"primary_taxonomy"`
	OrganizationName string `json:"organization_name"`
	DBA              string `json:"dba_other_names"`
	IsSubpart        string `json:"is_subpart"`
	Address          string `json:"address"`
	City             string `json:"city"`
	State            string `json:"state"`
	Zip              string `json:"zip"`
	Phone            string `json:"phone"`
	Fax              string `json:"fax"`
	MailingAddress   string `json:"mailing_address"`
	Official         string `json:"authorized_official"`
	OfficialTitle    string `json:"official_title"`
	OfficialPhone    string `json:"official_phone"`
	EnumerationDate  string `json:"enumeration_date"`
	LastUpdated      string `json:"last_updated"`
	AgeDays          *int   `json:"agency_age_days"`
	NewAgency        string `json:"new_agency"`
	RecentlyChanged  string `json:"recently_changed"`
	Status           string `json:"status"`
	NPI              string `json:"npi"`
	URL              string `json:"npi_lookup_url"`
	ChainSize        int    `json:"chain_size"`
}

func pickAddr(r *record, purpose string) address {
	for _, a := range r.Addresses {
		if a.Purpose == purpose {
			return a
		}
	}
	return address{}
}

func fmtPhone(p string) string {
	var d []rune
	for _, c := range p {
		if c >= '0' && c <= '9' {
			d = append(d, c)
		}
	}
	if len(d) == 10 {
		s := string(d)
		return "(" + s[:3] + ") " + s[3:6] + "-" + s[6:]
	}
	return p
}

func joinNonEmpty(sep string, xs ...string) string {
	var keep []string
	for _, x := range xs {
		if x != "" {
			keep = append(keep, x)
		}
	}
	return strings.Join(keep, sep)
}

func daysSince(today time.Time, d string) *int {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return nil
	}
	n := int(today.Sub(t).Hours() / 24)
	return &n
}

func toRow(rec *record, codes map[string]string, today time.Time, newDays int) *Lead {
	names := map[string]bool{}
	primary := ""
	for _, t := range rec.Taxes {
		if n, ok := codes[t.Code]; ok {
			names[n] = true
		}
		if t.Primary && primary == "" {
			primary = t.Desc
		}
	}
	if len(names) == 0 {
		return nil
	}
	var segs []string
	for n := range names {
		segs = append(segs, n)
	}
	sort.Strings(segs)
	loc, mail := pickAddr(rec, "LOCATION"), pickAddr(rec, "MAILING")
	enum, upd := rec.b("enumeration_date"), rec.b("last_updated")
	age, sinceUpd := daysSince(today, enum), daysSince(today, upd)
	var dbas []string
	for _, o := range rec.Other {
		if v, ok := o["organization_name"].(string); ok && v != "" {
			dbas = append(dbas, nice(v))
		}
	}
	official := strings.TrimSpace(joinNonEmpty(" ", rec.b("authorized_official_name_prefix"),
		rec.b("authorized_official_first_name"), rec.b("authorized_official_last_name")))
	z := loc.Postal
	zip := z
	if len(z) > 5 {
		zip = z[:5] + "-" + z[5:]
	}
	mz := mail.Postal
	if len(mz) > 5 {
		mz = mz[:5]
	}
	l := &Lead{
		Segment:          strings.Join(segs, " / "),
		PrimaryTaxonomy:  primary,
		OrganizationName: nice(rec.b("organization_name")),
		DBA:              strings.Join(dbas, "; "),
		IsSubpart:        rec.b("organizational_subpart"),
		Address:          nice(joinNonEmpty(" ", loc.Address1, loc.Address2)),
		City:             nice(loc.City),
		State:            loc.State,
		Zip:              zip,
		Phone:            fmtPhone(loc.Telephone),
		Fax:              fmtPhone(loc.Fax),
		MailingAddress:   joinNonEmpty(", ", nice(mail.Address1), nice(mail.City), mail.State, mz),
		Official:         nice(strings.ToUpper(official)),
		OfficialTitle:    nice(rec.b("authorized_official_title_or_position")),
		OfficialPhone:    fmtPhone(rec.b("authorized_official_telephone_number")),
		EnumerationDate:  enum,
		LastUpdated:      upd,
		AgeDays:          age,
		Status:           rec.b("status"),
		NPI:              rec.npi(),
		URL:              "https://npiregistry.cms.hhs.gov/provider-view/" + rec.npi(),
	}
	if age != nil && *age <= newDays {
		l.NewAgency = "Y"
	}
	a := 0
	if age != nil {
		a = *age
	}
	if a > newDays && sinceUpd != nil && *sinceUpd <= newDays {
		l.RecentlyChanged = "Y"
	}
	return l
}

func score(r *Lead) int {
	s := 0
	if r.NewAgency != "" {
		s += 45
	}
	if r.RecentlyChanged != "" {
		s += 20
	}
	if r.ChainSize == 1 {
		s += 15
	} else if r.ChainSize >= 10 {
		s += 10
	}
	if r.OfficialPhone != "" {
		s += 10
		if r.OfficialPhone != r.Phone {
			s += 10
		}
	}
	if s > 100 {
		s = 100
	}
	return s
}

type progressFn func(i, n int, seg, st string, kept int)

func collect(states, types []string, newDays int, zipPrefix string, progress progressFn, cancelled func() bool) []*Lead {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	leads := map[string]*Lead{}
	var order []string
	type step struct{ seg, st string }
	var steps []step
	for _, seg := range types {
		for _, st := range states {
			steps = append(steps, step{seg, st})
		}
	}
	for i, s := range steps {
		if cancelled != nil && cancelled() {
			break
		}
		if progress != nil {
			progress(i, len(steps), s.seg, s.st, len(leads))
		}
		cfg := segments[s.seg]
		rows := fetchAll(map[string]string{"taxonomy_description": cfg.search, "state": s.st}, zipPrefix, true)
		for k := range rows {
			r := toRow(&rows[k], cfg.codes, today, newDays)
			if r == nil || r.State != s.st {
				continue
			}
			if ex, ok := leads[r.NPI]; ok {
				if !strings.Contains(ex.Segment, r.Segment) {
					ex.Segment += " / " + r.Segment
				}
			} else {
				leads[r.NPI] = r
				order = append(order, r.NPI)
			}
		}
	}
	if progress != nil {
		progress(len(steps), len(steps), "", "", len(leads))
	}
	chains := map[string]int{}
	key := func(r *Lead) string { return strings.ToUpper(r.Official) + "\x00" + r.OfficialPhone }
	for _, r := range leads {
		chains[key(r)]++
	}
	out := make([]*Lead, 0, len(leads))
	for _, n := range order {
		r := leads[n]
		r.ChainSize = chains[key(r)]
		r.LeadScore = score(r)
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.LeadScore != b.LeadScore {
			return a.LeadScore > b.LeadScore
		}
		if a.State != b.State {
			return a.State < b.State
		}
		return a.City < b.City
	})
	return out
}

// ---------------------------------------------------------------- local web app

type job struct {
	mu       sync.Mutex
	Step     int     `json:"step"`
	Steps    int     `json:"steps"`
	Seg      string  `json:"seg"`
	State    string  `json:"state"`
	Kept     int     `json:"kept"`
	Finished bool    `json:"finished"`
	Error    *string `json:"error"`
	Cancel   bool    `json:"cancel"`
	Requests int64   `json:"requests"`
	calls0   int64
	rows     []*Lead
}

var (
	jobsMu   sync.Mutex
	jobs     = map[string]*job{}
	lastPing atomic.Int64
	started  = time.Now()
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func getJob(r *http.Request) *job {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	return jobs[r.URL.Query().Get("id")]
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func routes() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(uiHTML)
	})
	m.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		lastPing.Store(time.Now().UnixNano())
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	m.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		j := getJob(r)
		if j == nil {
			writeJSON(w, 404, map[string]string{"error": "unknown search"})
			return
		}
		j.mu.Lock()
		j.Requests = atomic.LoadInt64(&calls) - j.calls0
		b, _ := json.Marshal(j)
		j.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
	})
	m.HandleFunc("/api/results", func(w http.ResponseWriter, r *http.Request) {
		j := getJob(r)
		if j == nil {
			writeJSON(w, 404, map[string]string{"error": "not ready"})
			return
		}
		j.mu.Lock()
		defer j.mu.Unlock()
		if !j.Finished {
			writeJSON(w, 404, map[string]string{"error": "not ready"})
			return
		}
		rows := j.rows
		if rows == nil {
			rows = []*Lead{}
		}
		writeJSON(w, 200, map[string]any{"rows": rows, "error": j.Error, "cancelled": j.Cancel})
	})
	m.HandleFunc("/api/search", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		var req struct {
			States  []string `json:"states"`
			Types   []string `json:"types"`
			NewDays *int     `json:"new_days"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		var states, types []string
		for _, s := range req.States {
			if contains(allStates, s) {
				states = append(states, s)
			}
		}
		for _, t := range req.Types {
			if _, ok := segments[t]; ok {
				types = append(types, t)
			}
		}
		newDays := defaultNewDays
		if req.NewDays != nil {
			newDays = *req.NewDays
		}
		if len(states) == 0 || len(types) == 0 {
			writeJSON(w, 400, map[string]string{"error": "Pick at least one state and one agency type."})
			return
		}
		id := fmt.Sprintf("%016x%016x", rand.Uint64(), rand.Uint64())
		j := &job{Steps: len(states) * len(types), calls0: atomic.LoadInt64(&calls)}
		jobsMu.Lock()
		jobs = map[string]*job{id: j} // keep only the latest search
		jobsMu.Unlock()
		go func() {
			defer func() {
				if p := recover(); p != nil {
					msg := fmt.Sprint(p)
					j.mu.Lock()
					j.Error, j.Finished = &msg, true
					j.mu.Unlock()
				}
			}()
			rows := collect(states, types, newDays, "",
				func(i, n int, seg, st string, kept int) {
					j.mu.Lock()
					j.Step, j.Steps, j.Seg, j.State, j.Kept = i, n, seg, st, kept
					j.mu.Unlock()
				},
				func() bool { j.mu.Lock(); defer j.mu.Unlock(); return j.Cancel })
			j.mu.Lock()
			j.rows, j.Finished = rows, true
			j.mu.Unlock()
		}()
		writeJSON(w, 200, map[string]string{"id": id})
	})
	m.HandleFunc("/api/cancel", func(w http.ResponseWriter, r *http.Request) {
		if j := getJob(r); j != nil {
			j.mu.Lock()
			j.Cancel = true
			j.mu.Unlock()
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	hiddenRoutes(m)
	return m
}

func busy() bool {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	for _, j := range jobs {
		j.mu.Lock()
		f := j.Finished
		j.mu.Unlock()
		if !f {
			return true
		}
	}
	return false
}

func watchdog(srv *http.Server) {
	for {
		time.Sleep(5 * time.Second)
		if busy() {
			continue
		}
		lp := lastPing.Load()
		if lp == 0 && time.Since(started) > firstLoadGrace {
			break
		}
		if lp != 0 && time.Since(time.Unix(0, lp)) > idleQuit {
			break
		}
	}
	srv.Shutdown(context.Background())
}

func openBrowser(u string) {
	switch runtime.GOOS {
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	case "darwin":
		exec.Command("open", u).Start()
	default:
		exec.Command("xdg-open", u).Start()
	}
}

// ---------------------------------------------------------------- launcher

// stateFile records where the running helper listens, so a second double-click can reuse it.
func stateFile() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "LeadFinder", "server.json")
}

// runningURL returns the address of a live helper, or "" if none is running.
func runningURL() string {
	b, err := os.ReadFile(stateFile())
	if err != nil {
		return ""
	}
	var st struct{ URL string }
	if json.Unmarshal(b, &st) != nil || !strings.HasPrefix(st.URL, "http://127.0.0.1:") {
		return ""
	}
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(st.URL + "api/ping")
	if err != nil {
		return ""
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return ""
	}
	return st.URL
}

func noBrowser() bool { return os.Getenv("LEADFINDER_NO_BROWSER") != "" }

func serve() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	u := fmt.Sprintf("http://127.0.0.1:%d/", ln.Addr().(*net.TCPAddr).Port)
	fmt.Println("Lead Finder running at", u)
	sf := stateFile()
	os.MkdirAll(filepath.Dir(sf), 0o755)
	b, _ := json.Marshal(map[string]string{"url": u})
	os.WriteFile(sf, b, 0o644)
	defer func() { // remove the record only if it is still ours
		if cur, err := os.ReadFile(sf); err == nil && string(cur) == string(b) {
			os.Remove(sf)
		}
	}()
	srv := &http.Server{Handler: routes()}
	go watchdog(srv)
	if !noBrowser() {
		go func() { time.Sleep(400 * time.Millisecond); openBrowser(u) }()
	}
	srv.Serve(ln)
}

func main() {
	args := os.Args[1:]
	if contains(args, "--no-browser") {
		os.Setenv("LEADFINDER_NO_BROWSER", "1")
	}
	switch {
	case contains(args, "--states"):
		os.Exit(cliMain(args))
	case contains(args, "--serve"):
		serve()
		return
	}
	// Launcher: reuse a running helper, else start one in the background.
	if u := runningURL(); u != "" {
		fmt.Println("Lead Finder already running at", u)
		if !noBrowser() {
			openBrowser(u)
			time.Sleep(500 * time.Millisecond) // let the browser request go out before exiting
		}
		return
	}
	if exe, err := os.Executable(); err == nil {
		cmd := exec.Command(exe, "--serve")
		detach(cmd)
		if cmd.Start() == nil {
			cmd.Process.Release()
			return
		}
	}
	serve() // could not start in the background: just run here
}
