package elsevier

import (
	"strconv"
	"strings"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
)

// Pure mappers from Elsevier JSON to domain types (port of formatters.py).

func searchRoot(raw map[string]any) (map[string]any, error) {
	root, ok := raw["search-results"].(map[string]any)
	if !ok {
		return nil, domain.MalformedUpstream("Scopus returned an incomplete search response; result count is unknown.")
	}
	n, err := optCount(root["opensearch:totalResults"])
	if err != nil || n == nil {
		return nil, domain.MalformedUpstream("Scopus returned an incomplete search response; result count is unknown.")
	}
	return root, nil
}

func searchEntries(sr map[string]any) ([]map[string]any, error) {
	var entries []any
	switch x := sr["entry"].(type) {
	case nil:
	case []any:
		entries = x
	case map[string]any:
		entries = []any{x}
	default:
		return nil, domain.MalformedUpstream("Scopus returned malformed search entries.")
	}
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		m, ok := e.(map[string]any)
		if !ok {
			return nil, domain.MalformedUpstream("Scopus returned a malformed search entry.")
		}
		if errV, has := m["error"]; has {
			if str(sr["opensearch:totalResults"]) == "0" && strings.ToLower(strings.TrimSpace(str(errV))) == "result set was empty" {
				continue
			}
			return nil, domain.MalformedUpstream("Scopus returned an error in its search results.")
		}
		out = append(out, m)
	}
	return out, nil
}

func pageInfo(sr map[string]any, showing int, query string) domain.PageInfo {
	total, _ := optCount(sr["opensearch:totalResults"])
	ipp, _ := optCount(sr["opensearch:itemsPerPage"])
	si, _ := optCount(sr["opensearch:startIndex"])
	p := domain.PageInfo{Showing: showing, Query: query}
	if total != nil {
		p.TotalResults = *total
	}
	if ipp != nil {
		p.ItemsPerPage = *ipp
	} else {
		p.ItemsPerPage = showing
	}
	if si != nil {
		p.StartIndex = *si
	}
	return p
}

func findLink(v any, rel string) string {
	for _, l := range maps(v) {
		if str(l["@ref"]) == rel {
			return str(l["@href"])
		}
	}
	return ""
}

// MapSearchResults maps /content/search/scopus.
func MapSearchResults(raw map[string]any, query string) (domain.PaperPage, error) {
	sr, err := searchRoot(raw)
	if err != nil {
		return domain.PaperPage{}, err
	}
	entries, err := searchEntries(sr)
	if err != nil {
		return domain.PaperPage{}, err
	}
	papers := make([]domain.Paper, 0, len(entries))
	for _, e := range entries {
		cited, err := optCount(e["citedby-count"])
		if err != nil {
			return domain.PaperPage{}, err
		}
		p := domain.Paper{
			ScopusID:        stripPrefixID(str(e["dc:identifier"])),
			EID:             str(e["eid"]),
			Title:           str(e["dc:title"]),
			FirstAuthor:     str(e["dc:creator"]),
			Publication:     str(e["prism:publicationName"]),
			CoverDate:       str(e["prism:coverDate"]),
			CitedByCount:    cited,
			OpenAccess:      openAccess(e["openaccess"]),
			ScopusURL:       findLink(e["link"], "scopus"),
			DOI:             str(e["prism:doi"]),
			Volume:          str(e["prism:volume"]),
			Issue:           str(e["prism:issueIdentifier"]),
			PageRange:       str(e["prism:pageRange"]),
			AggregationType: str(e["prism:aggregationType"]),
			DocumentType:    str(e["subtypeDescription"]),
			Source:          "scopus",
		}
		for _, a := range maps(e["author"]) {
			name := str(a["authname"])
			if name == "" {
				name = str(a["indexed-name"])
			}
			if name == "" {
				given := str(a["given-name"])
				if given == "" {
					given = str(a["initials"])
				}
				parts := []string{}
				for _, s := range []string{str(a["surname"]), given} {
					if s != "" {
						parts = append(parts, s)
					}
				}
				name = strings.Join(parts, ", ")
			}
			p.Authors = append(p.Authors, domain.AuthorRef{Name: name, ScopusAuthorID: sp(str(a["authid"]))})
		}
		for _, a := range maps(e["affiliation"]) {
			p.Affiliations = append(p.Affiliations, domain.AffiliationRef{
				AffiliationID: sp(str(a["afid"])), Name: sp(str(a["affilname"])),
				City: sp(str(a["affiliation-city"])), Country: sp(str(a["affiliation-country"])),
			})
		}
		papers = append(papers, p)
	}
	return domain.PaperPage{PageInfo: pageInfo(sr, len(papers), query), Papers: papers}, nil
}

// MapAuthorSearch maps /content/search/author.
func MapAuthorSearch(raw map[string]any, query string) (domain.AuthorPage, error) {
	sr, err := searchRoot(raw)
	if err != nil {
		return domain.AuthorPage{}, err
	}
	entries, err := searchEntries(sr)
	if err != nil {
		return domain.AuthorPage{}, err
	}
	authors := make([]domain.Author, 0, len(entries))
	for _, e := range entries {
		docs, err := optCount(e["document-count"])
		if err != nil {
			return domain.AuthorPage{}, err
		}
		given := str(at(e, "preferred-name", "given-name"))
		if given == "" {
			given = str(at(e, "preferred-name", "initials"))
		}
		authors = append(authors, domain.Author{
			AuthorID:      strings.ReplaceAll(str(e["dc:identifier"]), "AUTHOR_ID:", ""),
			Name:          str(at(e, "preferred-name", "surname")) + ", " + given,
			DocumentCount: docs,
			Affiliation:   str(at(e, "affiliation-current", "affiliation-name")),
			Country:       str(at(e, "affiliation-current", "affiliation-country")),
			ORCID:         str(e["orcid"]),
			Source:        "scopus",
		})
	}
	return domain.AuthorPage{PageInfo: pageInfo(sr, len(authors), query), Authors: authors}, nil
}

// MapAffiliationSearch maps /content/search/affiliation.
func MapAffiliationSearch(raw map[string]any, query string) (domain.AffiliationPage, error) {
	sr, err := searchRoot(raw)
	if err != nil {
		return domain.AffiliationPage{}, err
	}
	entries, err := searchEntries(sr)
	if err != nil {
		return domain.AffiliationPage{}, err
	}
	affs := make([]domain.Affiliation, 0, len(entries))
	for _, e := range entries {
		docs, err := optCount(e["document-count"])
		if err != nil {
			return domain.AffiliationPage{}, err
		}
		affs = append(affs, domain.Affiliation{
			AffiliationID: strings.ReplaceAll(str(e["dc:identifier"]), "AFFILIATION_ID:", ""),
			Name:          str(e["affiliation-name"]),
			City:          str(e["city"]),
			Country:       str(e["country"]),
			DocumentCount: docs,
			ScopusURL:     findLink(e["link"], "scopus-affiliation"),
			Source:        "scopus",
		})
	}
	return domain.AffiliationPage{PageInfo: pageInfo(sr, len(affs), query), Affiliations: affs}, nil
}

func ceName(a map[string]any) string {
	given := str(a["ce:given-name"])
	if given == "" {
		given = str(a["ce:initials"])
	}
	return joinName(str(a["ce:surname"]), given)
}

// MapAbstract maps /content/abstract/*.
func MapAbstract(raw map[string]any) (domain.Abstract, error) {
	root, _ := raw["abstracts-retrieval-response"].(map[string]any)
	core, _ := at(root, "coredata").(map[string]any)
	if len(core) == 0 {
		return domain.Abstract{}, domain.NewError(domain.KindNotFound, 0, "No abstract record found in the Scopus response.")
	}
	authors := []domain.AuthorRef{}
	for _, a := range maps(at(root, "authors", "author")) {
		ref := domain.AuthorRef{Name: ceName(a), Affiliation: str(at(a, "affiliation", "ce:text"))}
		id := str(a["@auid"])
		ref.ScopusAuthorID = &id
		authors = append(authors, ref)
	}
	if len(authors) == 0 {
		switch creator := core["dc:creator"].(type) {
		case string:
			if creator != "" {
				authors = append(authors, domain.AuthorRef{Name: creator})
			}
		case map[string]any:
			al := maps(creator["author"])
			if len(al) > 10 {
				al = al[:10]
			}
			for _, a := range al {
				name := ceName(a)
				if name == "" {
					continue
				}
				authors = append(authors, domain.AuthorRef{Name: name, ScopusAuthorID: sp(str(a["@auid"]))})
			}
		}
	}
	cited, err := optCount(core["citedby-count"])
	if err != nil {
		return domain.Abstract{}, err
	}
	res := domain.Abstract{
		ScopusID:        stripPrefixID(str(core["dc:identifier"])),
		EID:             str(core["eid"]),
		Title:           str(core["dc:title"]),
		Abstract:        str(core["dc:description"]),
		Publication:     str(core["prism:publicationName"]),
		CoverDate:       str(core["prism:coverDate"]),
		CitedByCount:    cited,
		OpenAccess:      openAccess(core["openaccess"]),
		Authors:         authors,
		Keywords:        dollarValues(at(root, "authkeywords", "author-keyword")),
		SubjectAreas:    dollarValues(at(root, "subject-areas", "subject-area")),
		DOI:             str(core["prism:doi"]),
		PII:             str(core["pii"]),
		PubmedID:        str(core["pubmed-id"]),
		Volume:          str(core["prism:volume"]),
		Issue:           str(core["prism:issueIdentifier"]),
		PageRange:       str(core["prism:pageRange"]),
		Language:        str(at(root, "language", "@xml:lang")),
		AggregationType: str(core["prism:aggregationType"]),
		DocumentType:    str(core["subtypeDescription"]),
	}
	noAuthorAffiliation := true
	for _, a := range authors {
		if a.Affiliation != "" {
			noAuthorAffiliation = false
		}
	}
	if noAuthorAffiliation {
		for _, a := range maps(at(root, "affiliation")) {
			name := str(a["affilname"])
			if name == "" {
				continue
			}
			res.Affiliations = append(res.Affiliations, domain.AffiliationRef{
				Name: &name, City: sp(str(a["affiliation-city"])), Country: sp(str(a["affiliation-country"])),
			})
		}
	}
	return res, nil
}

// MapAuthorProfile maps /content/author/author_id/*.
func MapAuthorProfile(raw map[string]any) (domain.AuthorProfile, error) {
	root := raw["author-retrieval-response"]
	if l, ok := root.([]any); ok {
		root = nil
		if len(l) > 0 {
			root = l[0]
		}
	}
	core, _ := at(root, "coredata").(map[string]any)
	if len(core) == 0 {
		return domain.AuthorProfile{}, domain.NewError(domain.KindNotFound, 0, "No author record found in the Scopus response.")
	}
	profile := at(root, "author-profile")
	pref := at(profile, "preferred-name")
	surname, given, initials := str(at(pref, "ce:surname")), str(at(pref, "ce:given-name")), str(at(pref, "ce:initials"))

	counts := map[string]*int{}
	for name, v := range map[string]any{
		"h": at(root, "h-index"), "docs": core["document-count"],
		"citedby": core["cited-by-count"], "citations": core["citation-count"],
	} {
		n, err := optCount(v)
		if err != nil {
			return domain.AuthorProfile{}, err
		}
		counts[name] = n
	}
	gn := given
	if gn == "" {
		gn = initials
	}
	res := domain.AuthorProfile{
		AuthorID:      strings.ReplaceAll(str(core["dc:identifier"]), "AUTHOR_ID:", ""),
		Name:          joinName(surname, gn),
		Surname:       surname,
		GivenName:     given,
		Initials:      initials,
		HIndex:        counts["h"],
		DocumentCount: counts["docs"],
		CitedByCount:  counts["citedby"],
		CitationCount: counts["citations"],
		SubjectAreas:  dollarValues(at(root, "subject-areas", "subject-area")),
		ORCID:         str(at(profile, "orcid")),
	}
	aff := at(profile, "affiliation-current", "affiliation")
	if l, ok := aff.([]any); ok {
		aff = nil
		if len(l) > 0 {
			aff = l[0]
		}
	}
	if m, ok := aff.(map[string]any); ok && len(m) > 0 {
		inst := str(at(m, "ip-doc", "afdispname"))
		if inst == "" {
			inst = str(m["@affiliation-name"])
		}
		country := str(at(m, "ip-doc", "address", "country"))
		if country == "" {
			country = str(at(m, "ip-doc", "@country"))
		}
		ca := domain.CurrentAffiliation{Institution: inst, Country: country, City: str(at(m, "ip-doc", "address", "city"))}
		if ca != (domain.CurrentAffiliation{}) {
			res.Affiliation = &ca
		}
	}
	if pr, ok := at(profile, "publication-range").(map[string]any); ok && len(pr) > 0 {
		res.PublicationRange = &domain.PublicationRange{Start: str(pr["@start"]), End: str(pr["@end"])}
	}
	return res, nil
}

// MapCitationCount maps /content/abstract/citation-count.
func MapCitationCount(raw map[string]any) (domain.CitationCount, error) {
	results := maps(at(raw, "abstract-citations-response", "result"))
	if len(results) == 0 {
		return domain.CitationCount{}, domain.NewError(domain.KindNotFound, 0, "No citation data found for this record.")
	}
	first := results[0]
	cited, err := optCount(first["citationcount"])
	if err != nil {
		return domain.CitationCount{}, err
	}
	self, err := optCount(first["selfcitationcount"])
	if err != nil {
		return domain.CitationCount{}, err
	}
	return domain.CitationCount{ScopusID: str(first["scopus_id"]), DOI: sp(str(first["doi"])), CitedByCount: cited, SelfCitationCount: self}, nil
}

// MapCitationsOverview maps /content/abstract/citations.
func MapCitationsOverview(raw map[string]any) (domain.CitationsOverview, error) {
	info, _ := at(raw, "abstract-citations-response", "citeInfoMatrix", "citeInfoMatrixXML", "citationMatrix").(map[string]any)
	if len(info) == 0 {
		return domain.CitationsOverview{}, domain.NewError(domain.KindNotFound, 0, "No citation timeline data found for this record.")
	}
	total, err := optCount(info["citeCount"])
	if err != nil {
		return domain.CitationsOverview{}, err
	}
	var years []string
	for _, h := range maps(info["columnHeading"]) {
		if str(h["@type"]) == "YEAR" {
			years = append(years, str(h["$"]))
		}
	}
	perYear := map[string]*int{}
	rows := maps(info["citeCountHeader"])
	if len(rows) > 0 && len(years) > 0 {
		var values []any
		switch v := rows[0]["columnValue"].(type) {
		case []any:
			values = v
		case nil:
		default:
			values = []any{v}
		}
		for i, y := range years {
			if i < len(values) {
				n, err := optCount(values[i])
				if err != nil {
					return domain.CitationsOverview{}, err
				}
				perYear[y] = n
			} else {
				perYear[y] = nil
			}
		}
	}
	return domain.CitationsOverview{TotalCitations: total, CitationsByYear: perYear}, nil
}

// MapReferenceList extracts a bibliography from an abstract response
// (REF view first, FULL bibliography otherwise). Returns nil when absent.
func MapReferenceList(raw map[string]any) (*domain.ReferenceList, error) {
	root, ok := raw["abstracts-retrieval-response"].(map[string]any)
	if !ok {
		return nil, domain.MalformedUpstream("Scopus returned no abstract record for reference retrieval.")
	}
	container, view := map[string]any(nil), "REF"
	if refs, ok := root["references"].(map[string]any); ok {
		container = refs
	} else if bib, ok := at(root, "item", "bibrecord", "tail", "bibliography").(map[string]any); ok {
		container, view = bib, "FULL"
	}
	if container == nil {
		return nil, nil
	}
	totalRaw, has := container["@total-references"]
	if !has {
		totalRaw = container["@refcount"]
	}
	var total *int
	if totalRaw != nil {
		n, err := strconv.Atoi(strings.TrimSpace(str(totalRaw)))
		if err != nil || n < 0 {
			return nil, domain.MalformedUpstream("Scopus returned an invalid reference count.")
		}
		total = &n
	}
	var entries []any
	switch v := container["reference"].(type) {
	case nil:
	case []any:
		entries = v
	case map[string]any:
		entries = []any{v}
	default:
		return nil, domain.MalformedUpstream("Scopus returned malformed reference metadata.")
	}
	out := &domain.ReferenceList{View: view, Total: total}
	for _, e := range entries {
		r, err := mapReference(e)
		if err != nil {
			return nil, err
		}
		out.Entries = append(out.Entries, r)
	}
	return out, nil
}

func mapReference(e any) (domain.Reference, error) {
	entry, ok := e.(map[string]any)
	if !ok {
		return domain.Reference{}, domain.MalformedUpstream("Scopus returned a malformed reference entry.")
	}
	infoV, has := entry["ref-info"]
	if !has {
		infoV = entry
	}
	info, ok := infoV.(map[string]any)
	if !ok {
		return domain.Reference{}, domain.MalformedUpstream("Scopus returned malformed ref-info.")
	}
	ids := map[string]*string{}
	for _, it := range maps(at(info, "refd-itemidlist", "itemid")) {
		if t := str(it["@idtype"]); t != "" {
			ids[strings.ToUpper(t)] = text(it)
		}
	}
	title := text(at(info, "ref-title", "ref-titletext"))
	if title == nil {
		title = text(info["title"])
	}
	authorsV := at(info, "ref-authors", "author")
	if authorsV == nil {
		authorsV = at(info, "author-list", "author")
	}
	names := []string{}
	seen := map[string]bool{}
	for _, a := range maps(authorsV) {
		name := ""
		if n := text(a["ce:indexed-name"]); n != nil {
			name = *n
		} else {
			parts := []string{}
			if s := text(a["ce:surname"]); s != nil {
				parts = append(parts, *s)
			}
			g := text(a["ce:given-name"])
			if g == nil {
				g = text(a["ce:initials"])
			}
			if g != nil {
				parts = append(parts, *g)
			}
			name = strings.Join(parts, ", ")
		}
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	first := func(vs ...*string) *string {
		for _, v := range vs {
			if v != nil {
				return v
			}
		}
		return nil
	}
	r := domain.Reference{
		Position:         text(entry["@id"]),
		ScopusID:         first(text(info["scopus-id"]), ids["SGR"]),
		DOI:              first(text(info["ce:doi"]), ids["DOI"]),
		Title:            title,
		Authors:          names,
		Publication:      first(text(info["ref-sourcetitle"]), text(info["sourcetitle"])),
		PublicationYear:  text(at(info, "ref-publicationyear", "@first")),
		CoverDate:        text(info["prism:coverDate"]),
		Text:             first(text(entry["ref-fulltext"]), text(info["ref-text"])),
		ResolutionStatus: text(info["type"]),
	}
	if r.ScopusID == nil && r.DOI == nil && r.Title == nil && r.Publication == nil && len(r.Authors) == 0 && r.Text == nil {
		return domain.Reference{}, domain.MalformedUpstream("Scopus returned a reference without usable bibliographic metadata.")
	}
	return r, nil
}
