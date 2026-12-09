package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const cliUsage = `Command-line mode: write leads straight to a CSV file.

  "Lead Finder" --states TX OK LA
  "Lead Finder" --states ALL --types hospice --new-days 180 --out hospice_new.csv
  "Lead Finder" --states FL --zip 33

Options:
  --states   state codes, or ALL (required)
  --types    homehealth and/or hospice (default: both)
  --zip      only ZIP codes starting with these digits (2+ digits)
  --new-days window for the "new" and "recently changed" flags (default 365)
  --out      output file (default npi_leads.csv)
`

var columns = []string{"lead_score", "segment", "organization_name", "dba_other_names", "authorized_official",
	"official_title", "official_phone", "phone", "fax", "address", "city", "state", "zip",
	"mailing_address", "new_agency", "recently_changed", "chain_size", "enumeration_date",
	"last_updated", "agency_age_days", "is_subpart", "primary_taxonomy", "status", "npi",
	"npi_lookup_url"}

func (l *Lead) field(c string) string {
	switch c {
	case "lead_score":
		return strconv.Itoa(l.LeadScore)
	case "segment":
		return l.Segment
	case "organization_name":
		return l.OrganizationName
	case "dba_other_names":
		return l.DBA
	case "authorized_official":
		return l.Official
	case "official_title":
		return l.OfficialTitle
	case "official_phone":
		return l.OfficialPhone
	case "phone":
		return l.Phone
	case "fax":
		return l.Fax
	case "address":
		return l.Address
	case "city":
		return l.City
	case "state":
		return l.State
	case "zip":
		return l.Zip
	case "mailing_address":
		return l.MailingAddress
	case "new_agency":
		return l.NewAgency
	case "recently_changed":
		return l.RecentlyChanged
	case "chain_size":
		return strconv.Itoa(l.ChainSize)
	case "enumeration_date":
		return l.EnumerationDate
	case "last_updated":
		return l.LastUpdated
	case "agency_age_days":
		if l.AgeDays == nil {
			return ""
		}
		return strconv.Itoa(*l.AgeDays)
	case "is_subpart":
		return l.IsSubpart
	case "primary_taxonomy":
		return l.PrimaryTaxonomy
	case "status":
		return l.Status
	case "npi":
		return l.NPI
	case "npi_lookup_url":
		return l.URL
	}
	return ""
}

// parseArgs groups "--flag v1 v2 --other v3" into {"flag": [v1 v2], "other": [v3]}.
func parseArgs(args []string) map[string][]string {
	m := map[string][]string{}
	cur := ""
	for _, a := range args {
		if strings.HasPrefix(a, "--") {
			cur = strings.TrimPrefix(a, "--")
			if _, ok := m[cur]; !ok {
				m[cur] = nil
			}
		} else if cur != "" {
			m[cur] = append(m[cur], a)
		}
	}
	return m
}

func cliMain(args []string) int {
	opt := parseArgs(args)
	if _, ok := opt["help"]; ok || len(opt["states"]) == 0 {
		fmt.Print(cliUsage)
		return 2
	}
	var states []string
	for _, s := range opt["states"] {
		s = strings.ToUpper(s)
		if s == "ALL" {
			states = allStates
			break
		}
		if !contains(allStates, s) {
			fmt.Fprintf(os.Stderr, "Unknown state code: %s\n", s)
			return 2
		}
		states = append(states, s)
	}
	types := opt["types"]
	if len(types) == 0 {
		types = []string{"homehealth", "hospice"}
	}
	for _, t := range types {
		if _, ok := segments[t]; !ok {
			fmt.Fprintf(os.Stderr, "Unknown type: %s (use homehealth or hospice)\n", t)
			return 2
		}
	}
	newDays := defaultNewDays
	if v := opt["new-days"]; len(v) > 0 {
		n, err := strconv.Atoi(v[0])
		if err != nil {
			fmt.Fprintln(os.Stderr, "--new-days needs a number")
			return 2
		}
		newDays = n
	}
	zip := ""
	if v := opt["zip"]; len(v) > 0 {
		zip = v[0]
	}
	out := "npi_leads.csv"
	if v := opt["out"]; len(v) > 0 {
		out = v[0]
	}

	rows := collect(states, types, newDays, zip, func(i, n int, seg, st string, kept int) {
		if seg != "" {
			fmt.Printf("[%d/%d] %s %s ...  (%d agencies so far)\n", i+1, n, seg, st, kept)
		}
	}, nil)
	if len(rows) == 0 {
		fmt.Println("No results.")
		return 0
	}
	f, err := os.Create(out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	w := csv.NewWriter(f)
	w.UseCRLF = true
	w.Write(columns)
	for _, r := range rows {
		rec := make([]string, len(columns))
		for i, c := range columns {
			rec[i] = r.field(c)
		}
		w.Write(rec)
	}
	w.Flush()
	f.Close()
	nNew := 0
	for _, r := range rows {
		if r.NewAgency != "" {
			nNew++
		}
	}
	fmt.Printf("\n%d agencies written to %s  |  %d new in last %d days\n", len(rows), out, nNew, newDays)
	return 0
}
