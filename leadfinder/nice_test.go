package main

import "testing"

// Expected values are how names should read in the app and spreadsheets.
func TestNice(t *testing.T) {
	cases := map[string]string{
		"CLOSE TO HOME NURSING CARE LLC":        "Close to Home Nursing Care LLC",
		"BEACON HOSPICE, AN AMEDISYS COMPANY":   "Beacon Hospice, an Amedisys Company",
		"4651 E PEACH TREE DR NW":               "4651 E Peach Tree Dr NW",
		"PO BOX 1234":                           "PO Box 1234",
		"MCDONALD-O'NEIL HOME HEALTH":           "McDonald-O'Neil Home Health",
		"TLC HOME CARE INC":                     "TLC Home Care Inc",
		"ST. JOSEPH HOME HEALTH":                "St. Joseph Home Health",
		"P.C. HOME HEALTH, P.C.":                "P.C. Home Health, P.C.",
		"2ND CHANCE HOME/HOSPICE CARE":          "2nd Chance Home/Hospice Care",
		"400 RESERVOIR AVE STE 1K":              "400 Reservoir Ave Ste 1K",
		"9165 VT RT 12":                         "9165 VT Rt 12",
		"ROYAL AT HOME RI LLC":                  "Royal at Home RI LLC",
		"WE DO CARE IN OREGON":                  "We Do Care in Oregon",
		"1ST CHOICE HOME HEALTH OF MT PLEASANT": "1st Choice Home Health of Mt Pleasant",
		"SUNRISE HOME CARE LTD":                 "Sunrise Home Care Ltd",
		"CAREFINDERS.COM":                       "carefinders.com",
		"WM SMITH":                              "Wm Smith",
		"MS. JANE DOE":                          "Ms. Jane Doe",
		"Already Mixed Case LLC":                "Already Mixed Case LLC",
		"VP OF OPERATIONS":                      "VP of Operations",
		"& SONS":                                "& Sons",
		"":                                      "",
		"D'ANGELO HOSPICE":                      "D'Angelo Hospice",
		"\u00c1NGEL CARE":                       "\u00c1ngel Care",
		"A PLUS HOME CARE":                      "A Plus Home Care",
	}
	for in, want := range cases {
		if got := nice(in); got != want {
			t.Errorf("nice(%q) = %q, want %q", in, got, want)
		}
	}
}
