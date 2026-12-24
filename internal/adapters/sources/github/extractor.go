package github

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"vacant/internal/app"
	"vacant/internal/domain"
)

var (
	ErrInvalidExtractorConfig = errors.New("invalid github extractor config")

	htmlCommentPattern        = regexp.MustCompile(`(?s)<!--.*?-->`)
	markdownLinkPattern       = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]+)\)`)
	uriSchemePattern          = regexp.MustCompile(`(?i)\b(?:mailto|tel):[^\s<>"')\]]+`)
	httpURLPattern            = regexp.MustCompile(`(?i)https?://[^\s<>"')\]]+`)
	emailPattern              = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)
	mentionPattern            = regexp.MustCompile(`(?:^|[^a-zA-Z0-9._/])@[a-zA-Z0-9](?:[a-zA-Z0-9._-]*[a-zA-Z0-9])?(?:/[a-zA-Z0-9._-]+)?`)
	intlPhonePattern          = regexp.MustCompile(`\+\d{1,3}[\s.-]?(?:\(\d{2,3}\)[\s.-]?)?(?:\d[\s.-]?){7,12}\d`)
	parenPhonePattern         = regexp.MustCompile(`\(\d{2,3}\)\s*\d{4,5}[\s.-]?\d{4}\b`)
	dddPhonePattern           = regexp.MustCompile(`\b\d{2}[\s.-](?:9\d{4}|\d{4})[\s.-]?\d{4}\b`)
	mobileDashPhonePattern    = regexp.MustCompile(`\b9\d{4}-\d{4}\b`)
	compactMobilePhonePattern = regexp.MustCompile(`\b(?:55)?\d{2}9\d{8}\b`)
	uncheckedTaskPattern      = regexp.MustCompile(`^\s*[-*]\s+\[\s\]\s*`)
	checkedTaskPattern        = regexp.MustCompile(`^\s*[-*]\s+\[[xX]\]\s*`)
)

type sectionKey string

const (
	sectionRole         sectionKey = "role"
	sectionCompany      sectionKey = "company"
	sectionCompanyDesc  sectionKey = "company_desc"
	sectionDescription  sectionKey = "description"
	sectionLocation     sectionKey = "location"
	sectionRequirements sectionKey = "requirements"
	sectionBenefits     sectionKey = "benefits"
	sectionContract     sectionKey = "contract"
	sectionCurrency     sectionKey = "currency"
	sectionSalary       sectionKey = "salary"
	sectionApply        sectionKey = "apply"
	sectionJobLink      sectionKey = "job_link"
	sectionLevel        sectionKey = "level"
	sectionWorkModel    sectionKey = "work_model"
	sectionStack        sectionKey = "stack"
	sectionLabels       sectionKey = "labels"
)

type labelClassification struct {
	area              domain.Area
	areaFallback      domain.Area
	areaConflict      bool
	level             domain.Level
	levelConflict     bool
	contractType      domain.ContractType
	contractConflict  bool
	workModel         domain.WorkModel
	workModelConflict bool
}

type titleDetails struct {
	role              string
	company           string
	workModel         domain.WorkModel
	contractType      domain.ContractType
	level             domain.Level
	workModelConflict bool
	leadingTag        string
}

type headingMatcher func(heading string) (key sectionKey, core bool, abort bool)

func claimLabelValue[T comparable](current *T, conflict *bool, next T) {
	var zero T
	if next == zero {
		return
	}
	if *current != zero && *current != next {
		*conflict = true
	}
	*current = next
}

func resolveConflict[T comparable](value T, conflict bool) T {
	if conflict {
		var zero T
		return zero
	}
	return value
}

func classifyLabels(classifier *app.Classifier, labels []string) labelClassification {
	var out labelClassification
	for _, label := range labels {
		c := classifier.Classify(label)
		if c.Area == domain.AreaSoftwareEngineer {
			out.areaFallback = c.Area
		} else {
			claimLabelValue(&out.area, &out.areaConflict, c.Area)
		}
		claimLabelValue(&out.level, &out.levelConflict, c.Level)
		claimLabelValue(&out.contractType, &out.contractConflict, c.ContractType)
		claimLabelValue(&out.workModel, &out.workModelConflict, c.WorkModel)
	}
	out.area = resolveConflict(out.area, out.areaConflict)
	out.level = resolveConflict(out.level, out.levelConflict)
	out.contractType = resolveConflict(out.contractType, out.contractConflict)
	out.workModel = resolveConflict(out.workModel, out.workModelConflict)
	return out
}

func applyTitleTag(
	c *app.Classifier,
	tag string,
	workModel *domain.WorkModel,
	workModelConflict *bool,
	contractType *domain.ContractType,
	level *domain.Level,
) bool {
	classified := c.Classify(tag)
	claimLabelValue(workModel, workModelConflict, classified.WorkModel)
	if classified.ContractType != "" && *contractType == "" {
		*contractType = classified.ContractType
	}
	if classified.Level != "" && *level == "" {
		*level = classified.Level
	}
	return classified.WorkModel != "" || classified.ContractType != "" || classified.Level != ""
}

func parseBracketedTitle(classifier *app.Classifier, title string) titleDetails {
	var out titleDetails
	rest := strings.TrimSpace(title)
	for strings.HasPrefix(rest, "[") {
		end := strings.IndexByte(rest, ']')
		if end < 0 {
			break
		}
		tag := strings.TrimSpace(rest[1:end])
		if out.leadingTag == "" {
			out.leadingTag = tag
		}
		rest = strings.TrimSpace(rest[end+1:])
		applyTitleTag(classifier, tag, &out.workModel, &out.workModelConflict, &out.contractType, &out.level)
	}
	for strings.HasSuffix(rest, "]") {
		start := strings.LastIndexByte(rest, '[')
		if start < 0 {
			break
		}
		tag := strings.TrimSpace(rest[start+1 : len(rest)-1])
		if !applyTitleTag(classifier, tag, &out.workModel, &out.workModelConflict, &out.contractType, &out.level) {
			break
		}
		rest = strings.TrimSpace(rest[:start])
	}
	out.workModel = resolveConflict(out.workModel, out.workModelConflict)
	out.role, out.company = splitRoleAndCompany(rest)
	return out
}

func splitRoleAndCompany(text string) (string, string) {
	if idx := lastASCIINA(text); idx >= 0 {
		return strings.TrimSpace(text[:idx]), strings.TrimSpace(text[idx+4:])
	}
	for _, sep := range []string{" - ", " \u2013 ", " \u2014 ", " | ", " @ "} {
		if idx := strings.LastIndex(text, sep); idx >= 0 {
			return strings.TrimSpace(text[:idx]), strings.TrimSpace(text[idx+len(sep):])
		}
	}
	return strings.TrimSpace(text), ""
}

func lastASCIINA(s string) int {
	for i := len(s) - 4; i >= 0; i-- {
		if (s[i] == ' ' || s[i] == '\t') &&
			(s[i+1] == 'n' || s[i+1] == 'N') &&
			(s[i+2] == 'a' || s[i+2] == 'A') &&
			(s[i+3] == ' ' || s[i+3] == '\t') {
			return i
		}
	}
	return -1
}

func firstClassified[T comparable](c *app.Classifier, pick func(app.Classification) T, texts ...string) T {
	var zero T
	for _, text := range texts {
		if text == "" {
			continue
		}
		if v := pick(c.Classify(text)); v != zero {
			return v
		}
	}
	return zero
}

func firstSet[T comparable](preferred, fallback T) T {
	var zero T
	if preferred != zero {
		return preferred
	}
	return fallback
}

func resolveWorkModel(
	classifier *app.Classifier,
	labels labelClassification,
	parsed titleDetails,
	texts ...string,
) domain.WorkModel {
	if labels.workModel != "" || labels.workModelConflict {
		return labels.workModel
	}
	if !parsed.workModelConflict && parsed.workModel != "" {
		return parsed.workModel
	}
	return firstClassified(classifier,
		func(c app.Classification) domain.WorkModel { return c.WorkModel },
		texts...)
}

func resolveContractType(
	classifier *app.Classifier,
	labels labelClassification,
	parsed titleDetails,
	sectionText string,
	role string,
) domain.ContractType {
	if labels.contractType != "" || labels.contractConflict {
		return labels.contractType
	}
	return firstSet(
		firstClassified(classifier,
			func(c app.Classification) domain.ContractType { return c.ContractType },
			sectionText),
		firstSet(parsed.contractType, classifier.Classify(role).ContractType),
	)
}

func resolveLevel(
	classifier *app.Classifier,
	labels labelClassification,
	parsed titleDetails,
	sectionText string,
	role string,
) domain.Level {
	if labels.level != "" || labels.levelConflict {
		return labels.level
	}
	return firstSet(
		firstClassified(classifier,
			func(c app.Classification) domain.Level { return c.Level },
			sectionText),
		firstSet(parsed.level, classifier.Classify(role).Level),
	)
}

func resolveAreaWithoutStack(
	classifier *app.Classifier,
	role string,
	titleTag string,
	labels labelClassification,
	description string,
) domain.Area {
	roleArea := classifier.ClassifyTitleArea(role)
	if roleArea != "" && roleArea != domain.AreaSoftwareEngineer {
		return roleArea
	}
	if titleTag != "" && titleTag != role {
		titleArea := classifier.ClassifyTitleArea(titleTag)
		if titleArea != "" && titleArea != domain.AreaSoftwareEngineer {
			return titleArea
		}
	}
	if labels.area != "" {
		return labels.area
	}
	if roleArea == domain.AreaSoftwareEngineer {
		return domain.AreaSoftwareEngineer
	}
	if !labels.areaConflict && labels.areaFallback == domain.AreaSoftwareEngineer {
		return domain.AreaSoftwareEngineer
	}
	if description != "" {
		return classifier.ClassifyBodyArea(description)
	}
	return ""
}

func parseSections(body string, match headingMatcher) (map[sectionKey]string, bool) {
	normalized := strings.ReplaceAll(body, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	normalized = htmlCommentPattern.ReplaceAllString(normalized, "")

	lines := strings.Split(normalized, "\n")
	sections := map[sectionKey][]string{}
	var current sectionKey
	hasCore := false

	for _, line := range lines {
		if heading, isHeading := parseMarkdownHeading(line); isHeading {
			key, core, abort := match(heading)
			if abort {
				return nil, false
			}
			current = key
			if core {
				hasCore = true
			}
			continue
		}
		if current == "" {
			continue
		}
		if uncheckedTaskPattern.MatchString(line) {
			continue
		}
		cleaned := checkedTaskPattern.ReplaceAllString(line, "")
		sections[current] = append(sections[current], cleaned)
	}

	if !hasCore {
		return nil, false
	}

	out := make(map[sectionKey]string, len(sections))
	for key, secLines := range sections {
		joined := strings.TrimSpace(strings.Join(secLines, "\n"))
		if isEmptyFormAnswer(joined) {
			continue
		}
		scrubbed := strings.TrimSpace(scrubContactData(joined))
		if scrubbed != "" {
			out[key] = scrubbed
		}
	}
	return out, true
}

func parseMarkdownHeading(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	hashes := 0
	for hashes < len(trimmed) && trimmed[hashes] == '#' {
		hashes++
	}
	if hashes < 2 || hashes > 3 || hashes >= len(trimmed) {
		return "", false
	}
	if trimmed[hashes] != ' ' && trimmed[hashes] != '\t' {
		return "", false
	}
	text := strings.TrimSpace(trimmed[hashes:])
	text = strings.NewReplacer("*", "", "_", "", "`", "").Replace(text)
	text = strings.TrimLeftFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	text = strings.TrimSpace(strings.TrimSuffix(text, ":"))
	return foldAccentsASCII(strings.ToLower(collapseSpaces(text))), text != ""
}

func isEmptyFormAnswer(text string) bool {
	folded := foldAccentsASCII(strings.ToLower(strings.TrimSpace(strings.Trim(text, "_*`"))))
	return folded == "" || folded == "no response" || folded == "sem resposta"
}

func scrubContactData(text string) string {
	cleaned := markdownLinkPattern.ReplaceAllStringFunc(text, func(match string) string {
		parts := markdownLinkPattern.FindStringSubmatch(match)
		if len(parts) < 3 {
			return match
		}
		target := strings.TrimSpace(parts[2])
		if isContactURI(target) {
			return ""
		}
		return match
	})
	cleaned = uriSchemePattern.ReplaceAllString(cleaned, "")
	cleaned = httpURLPattern.ReplaceAllStringFunc(cleaned, func(raw string) string {
		if isProfileURL(trimURLPunctuation(raw)) {
			return ""
		}
		return raw
	})
	cleaned = emailPattern.ReplaceAllString(cleaned, "")
	cleaned = mentionPattern.ReplaceAllStringFunc(cleaned, func(match string) string {
		at := strings.IndexByte(match, '@')
		if at < 0 {
			return match
		}
		handle := match[at:]
		if strings.HasPrefix(strings.ToLower(handle), "@nestjs/") {
			return match
		}
		return match[:at]
	})
	cleaned = intlPhonePattern.ReplaceAllString(cleaned, "")
	cleaned = parenPhonePattern.ReplaceAllString(cleaned, "")
	cleaned = dddPhonePattern.ReplaceAllString(cleaned, "")
	cleaned = mobileDashPhonePattern.ReplaceAllString(cleaned, "")
	cleaned = compactMobilePhonePattern.ReplaceAllString(cleaned, "")
	return cleaned
}

func isContactURI(target string) bool {
	lower := strings.ToLower(strings.TrimSpace(target))
	if strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "tel:") {
		return true
	}
	return isProfileURL(target)
}

func isProfileURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return false
	}
	path := strings.ToLower(strings.Trim(u.EscapedPath(), "/"))
	trimmedHost := strings.TrimPrefix(host, "www.")
	trimmedHost = strings.TrimPrefix(trimmedHost, "m.")

	if trimmedHost == "linkedin.com" || strings.HasSuffix(trimmedHost, ".linkedin.com") {
		return path == "in" || strings.HasPrefix(path, "in/") || path == "pub" || strings.HasPrefix(path, "pub/")
	}
	switch trimmedHost {
	case "github.com", "gist.github.com", "gitlab.com":
		if path == "" || strings.HasPrefix(path, "sponsors/") {
			return path != ""
		}
		return !strings.Contains(path, "/")
	case "x.com", "twitter.com", "instagram.com", "facebook.com", "fb.com",
		"tiktok.com", "threads.net", "bsky.app",
		"t.me", "telegram.me", "telegram.dog",
		"wa.me", "api.whatsapp.com", "whatsapp.com",
		"lattes.cnpq.br", "about.me", "linktr.ee", "bio.link", "beacons.ai":
		return true
	case "discord.com", "discordapp.com":
		return strings.HasPrefix(path, "users/")
	case "medium.com":
		return strings.HasPrefix(path, "@")
	}
	return strings.HasPrefix(path, "@")
}

func extractApplyLink(section string) string {
	if section == "" {
		return ""
	}
	for _, parts := range markdownLinkPattern.FindAllStringSubmatch(section, -1) {
		if len(parts) < 3 {
			continue
		}
		if link := validHTTPURL(parts[2]); link != "" {
			return link
		}
	}
	for _, match := range httpURLPattern.FindAllString(section, -1) {
		if link := validHTTPURL(match); link != "" {
			return link
		}
	}
	return ""
}

func validHTTPURL(raw string) string {
	candidate := trimURLPunctuation(raw)
	u, err := url.Parse(candidate)
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme == "http" || scheme == "https") && u.Hostname() != "" {
		return candidate
	}
	return ""
}

func trimURLPunctuation(raw string) string {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimPrefix(trimmed, "<")
	return strings.TrimRight(trimmed, ".,;:)>]}")
}

func resolveBrazilianOrRemoteLocation(locationText string, workModel domain.WorkModel) domain.Location {
	text := strings.TrimSpace(locationText)
	if text == "" {
		return domain.Location{}
	}
	if workModel == domain.WorkModelRemote {
		if scope, ok := app.ExtractRemoteScope(text); ok {
			return domain.RemoteLocation(scope)
		}
		if isBrazilianLocation(text) {
			return brazilRemoteLocation()
		}
		return domain.Location{}
	}
	if country, ok := app.ExtractCountry(text); ok {
		return domain.CountryLocation(country)
	}
	if isBrazilianLocation(text) {
		return brazilCountryLocation()
	}
	return domain.Location{}
}

func brazilCountryLocation() domain.Location {
	br, err := domain.NewCountry("BR")
	if err != nil {
		return domain.Location{}
	}
	return domain.CountryLocation(br)
}

func brazilRemoteLocation() domain.Location {
	br, err := domain.NewCountry("BR")
	if err != nil {
		return domain.Location{}
	}
	scope, err := domain.CountriesScope(br)
	if err != nil {
		return domain.Location{}
	}
	return domain.RemoteLocation(scope)
}

func isBrazilianLocation(text string) bool {
	if containsBrazilianUF(text) {
		return true
	}
	lowerRaw := strings.ToLower(text)
	if containsPhrase(lowerRaw, "par\u00e1") {
		return true
	}
	folded := foldAccentsASCII(lowerRaw)
	for _, place := range brazilianPlaceNames() {
		if containsPhrase(folded, place) {
			return true
		}
	}
	return false
}

func containsBrazilianUF(text string) bool {
	trimmed := strings.TrimSpace(text)
	if isUnambiguousStandaloneUF(trimmed) {
		return true
	}
	if strings.EqualFold(trimmed, "BR") {
		return true
	}
	tokens := strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for i, token := range tokens {
		if !isBrazilianUFCode(strings.ToUpper(token)) && strings.ToUpper(token) != "BR" {
			continue
		}
		if token != strings.ToUpper(token) {
			continue
		}
		if i > 0 && hasUFSeparatorBefore(text, tokens[i-1], token) {
			return true
		}
		if isUnambiguousStandaloneUF(token) {
			return true
		}
	}
	return false
}

func hasUFSeparatorBefore(text, prev, uf string) bool {
	pattern := prev + "/" + uf
	if strings.Contains(text, pattern) {
		return true
	}
	for _, sep := range []string{" - ", " \u2013 ", " \u2014 ", ", ", " ("} {
		if strings.Contains(text, prev+sep+uf) {
			return true
		}
	}
	return false
}

func isUnambiguousStandaloneUF(code string) bool {
	switch code {
	case "SP", "RJ", "MG", "DF", "RS", "SC", "PR", "BA", "PE", "CE", "ES",
		"RN", "PB", "RO", "RR", "AP", "AC", "SE", "PI":
		return true
	}
	return false
}

func isBrazilianUFCode(code string) bool {
	if isUnambiguousStandaloneUF(code) {
		return true
	}
	switch code {
	case "GO", "AM", "PA", "MA", "AL", "MT", "MS", "TO":
		return true
	}
	return false
}

func containsPhrase(haystack, phrase string) bool {
	from := 0
	for {
		idx := strings.Index(haystack[from:], phrase)
		if idx < 0 {
			return false
		}
		start := from + idx
		end := start + len(phrase)
		beforeOK := start == 0 || !isWordChar(runeBefore(haystack[:start]))
		afterOK := end == len(haystack) || !isWordChar(runeAfter(haystack[end:]))
		if beforeOK && afterOK {
			return true
		}
		from = start + 1
	}
}

func runeBefore(s string) rune {
	var last rune
	for _, r := range s {
		last = r
	}
	return last
}

func runeAfter(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}

func isWordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func brazilianPlaceNames() []string {
	return []string{
		"brasil", "brazil",
		"acre", "alagoas", "amapa", "amazonas", "bahia", "ceara",
		"distrito federal", "espirito santo", "goias", "maranhao",
		"mato grosso", "mato grosso do sul", "minas gerais", "paraiba",
		"parana", "pernambuco", "piaui", "rio de janeiro",
		"rio grande do norte", "rio grande do sul", "rondonia", "roraima",
		"santa catarina", "sao paulo", "sergipe", "tocantins",
		"belo horizonte", "brasilia", "curitiba", "porto alegre",
		"florianopolis", "recife", "salvador", "fortaleza", "campinas",
		"goiania", "manaus", "belem", "vitoria", "joinville", "blumenau",
		"maringa", "londrina", "sorocaba", "ribeirao preto",
		"sao jose dos campos", "sao jose do rio preto", "uberlandia",
		"barueri", "alphaville", "osasco", "niteroi", "natal", "joao pessoa",
		"maceio", "aracaju", "teresina", "sao luis", "cuiaba",
		"campo grande", "palmas", "porto velho", "boa vista", "macapa",
		"rio branco", "sao bernardo do campo", "santo andre",
		"sao caetano do sul", "guarulhos", "jundiai", "bauru", "piracicaba",
		"caxias do sul", "pelotas", "santa maria", "juiz de fora",
		"contagem", "betim", "vila velha", "campina grande", "caruaru",
		"feira de santana", "aparecida de goiania", "anapolis", "petropolis",
		"volta redonda", "campos dos goytacazes", "santos", "sao vicente",
		"diadema", "maua", "indaiatuba", "americana", "franca", "araraquara",
		"sao carlos", "presidente prudente", "marilia", "cascavel",
		"foz do iguacu", "ponta grossa", "itajai", "balneario camboriu",
		"chapeco", "criciuma", "uberaba", "montes claros",
		"governador valadares", "ipatinga", "pouso alegre", "nova lima",
		"novo hamburgo", "sao leopoldo", "canoas", "gravatai", "passo fundo",
		"jaragua do sul", "palhoca", "sao jose", "lauro de freitas",
		"camacari", "jaboatao dos guararapes", "olinda", "parnamirim",
		"serra", "cariacica", "cachoeiro de itapemirim", "dourados",
		"rondonopolis", "sinop", "santarem", "maraba", "imperatriz",
		"petrolina", "mossoro", "sobral", "juazeiro do norte", "arapiraca",
		"araguaina",
	}
}

func parsePortugueseSalary(section string) domain.Salary {
	if section == "" {
		return domain.Salary{}
	}
	if salary, ok := parseSalaryWithExplicitPeriod(section); ok {
		return salary
	}
	for _, line := range strings.Split(section, "\n") {
		if salary, ok := parseSalaryWithExplicitPeriod(line); ok {
			return salary
		}
	}
	return domain.Salary{}
}

func parseSalaryWithExplicitPeriod(text string) (domain.Salary, bool) {
	normalized, ok := normalizeSalaryPeriod(text)
	if !ok {
		return domain.Salary{}, false
	}
	return app.ParseSalary(normalized)
}

func normalizeSalaryPeriod(text string) (string, bool) {
	folded := foldAccentsASCII(strings.ToLower(text))
	words := strings.FieldsFunc(folded, func(r rune) bool { return !unicode.IsLetter(r) })
	hasPeriod := false
	for _, word := range words {
		switch word {
		case "h", "hr", "hrs", "hs", "hora", "horas", "hour", "hours", "hourly", "horario",
			"mo", "mes", "meses", "month", "months", "monthly", "mensal", "mensais",
			"yr", "ano", "anos", "year", "years", "yearly", "annual", "annually", "\x61nual", "anuais":
			hasPeriod = true
		}
	}
	if !hasPeriod {
		return "", false
	}
	replacer := strings.NewReplacer(
		"mensais", "mensal",
		"anuais", "ano",
		"\x61nual", "ano",
		"hrs", "horas",
		"hs", "horas",
		"hor\u00e1rio", "hora",
		"horario", "hora",
	)
	return replacer.Replace(strings.ToLower(text)), true
}

func firstSectionText(sections map[sectionKey]string, keys ...sectionKey) string {
	for _, key := range keys {
		if text := strings.TrimSpace(sections[key]); text != "" {
			return text
		}
	}
	return ""
}

func detectPostingLanguage(role string, sections map[sectionKey]string, keys ...sectionKey) domain.ContentLanguage {
	var parts []string
	if role != "" {
		parts = append(parts, role)
	}
	for _, key := range keys {
		if text := sections[key]; text != "" {
			parts = append(parts, text)
		}
	}
	language, ok := app.ExtractContentLanguage(strings.Join(parts, "\n"))
	if !ok {
		return domain.ContentLanguage{}
	}
	return language
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func foldAccentsASCII(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 0xe0 && r <= 0xe5:
			return 'a'
		case r == 0xe7:
			return 'c'
		case r >= 0xe8 && r <= 0xeb:
			return 'e'
		case r >= 0xec && r <= 0xef:
			return 'i'
		case r == 0xf1:
			return 'n'
		case r >= 0xf2 && r <= 0xf6:
			return 'o'
		case r >= 0xf9 && r <= 0xfc:
			return 'u'
		case r == 0xfd || r == 0xff:
			return 'y'
		}
		return r
	}, s)
}
