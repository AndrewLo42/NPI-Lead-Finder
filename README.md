# Lead Finder

Find home health and hospice agencies in any U.S. state, with the decision-maker's name and direct phone number, using the free public [CMS NPI Registry](https://npiregistry.cms.hhs.gov/). It's built for sales teams who aren't technical: double-click the app, pick states, and get a sortable, filterable lead list in your browser.

## What it does

- **Searches every agency in the states you choose.** The registry returns at most 1,200 results per query, so Lead Finder splits each state by ZIP code until it gets them all.
- **Shows the decision-maker.** That's the NPI "authorized official", usually the owner or administrator, with their title and direct phone.
- **Scores and tags each lead:**
  - **New:** registered within the last 3–24 months, a window you choose.
  - **Changed:** an older agency whose record was updated recently. This often means a new owner, a move or a new administrator.
  - **Independent or Chain:** how many agencies the same contact runs.
- **Makes CRM entry quick:** copy buttons next to names and phone numbers, a "Copy contact card" for each agency, and a CSV download of whatever you're viewing. Downloaded agencies are hidden from later searches, so nothing gets exported twice.
- **Remembers agencies you've already worked.** Hide them and they're left out of future searches. The hidden list can be exported and imported to share it with teammates, or imported from a CRM export with an NPI column.
- **Writes names in normal capitals.** The registry stores names in ALL CAPS; the app shows "Sunrise Home Health of Maine LLC" instead.

## Using it

Download the zip for your computer from the [Releases](../../releases) page, unzip it and double-click **Lead Finder**. Each zip includes a "How to install" guide, which covers the one-time security prompt for unsigned apps.

| | Requirements |
|---|---|
| Mac | macOS 12 or newer, Apple Silicon or Intel |
| Windows | Windows 10 or 11, 64-bit |

An internet connection is required. The app runs a small local web server on `127.0.0.1`, opens your browser to it, and quits a few minutes after you close the tab. It sends nothing anywhere except requests to the public NPI Registry.

### Command line

The same program can write a CSV without opening the browser:

```bash
"Lead Finder" --states RI VT --types homehealth hospice --new-days 365 --out leads.csv
```

Use `--states ALL` for every state, and `--zip 021` to limit the search to a ZIP prefix.

## Building

Building needs [Go](https://go.dev/dl/) and, on a Mac, Xcode Command Line Tools for `lipo` and `codesign`.

```bash
./build.sh            # or ./build.sh /path/to/go
```

This writes `dist/Lead Finder for Mac.zip` (a universal, ad-hoc signed `.app`) and `dist/Lead Finder for Windows.zip`. The Windows `.exe` is cross-compiled. `make_icon.py` redraws the icon and needs Pillow.

| Path | What it is |
|---|---|
| `leadfinder/main.go` | Registry search, lead scoring, local web server, launcher |
| `leadfinder/hidden.go` | The "already seen" list, stored in the user's settings folder |
| `leadfinder/cli.go` | Command-line mode |
| `ui.html` | The browser screen. It's embedded into the program at build time |
| `How to install*.txt` | The guides placed in each zip |

## Notes

- NPI data is public, from the U.S. Centers for Medicare & Medicaid Services. Contact details come from what agencies file and may be out of date.
- Telemarketing and do-not-call rules still apply to these numbers.
- The apps are unsigned, so macOS and Windows show a warning the first time they're opened.

Built with [Claude Code](https://claude.com/claude-code).
