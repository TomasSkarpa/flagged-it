package api

import (
	crand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flagged-it/internal/data"
	"flagged-it/internal/data/models"
	"flagged-it/internal/games/facts"
	"flagged-it/internal/games/guessing"
	"flagged-it/internal/utils"
	"log"
	"math/rand"
	"net/http"
	"strings"
	"sync"
	"time"
)

var (
	countries = []models.Country{}
	factsData = make(map[string]models.CountryFacts)
)

func init() {
	countries = data.LoadCountries()
	factsData = data.LoadCountryFacts()
}

// getTranslatedCountry creates a copy of the country with translated name in Common field
func getTranslatedCountry(country models.Country, locale string) models.Country {
	// Get the translated name first - use pointer to ensure method works correctly
	translatedName := (&country).GetTranslatedName(locale)

	// Log warning only if translation actually failed (translation doesn't exist in map)
	if locale != "en" && country.Name.Translations != nil {
		if _, exists := country.Name.Translations[locale]; !exists && translatedName == country.Name.Common {
			log.Printf("WARNING: Translation missing for locale '%s', country '%s' (CCA2: %s)",
				locale, country.Name.Common, country.CCA2)
		}
	}

	// Create a new country struct with translated name
	translated := country
	// Set the common field to the translated name
	translated.Name.Common = translatedName
	// Clear the translations map to avoid confusion - the common field is already translated
	// This ensures the frontend uses the translated common field
	translated.Name.Translations = nil
	if len(country.Capital) > 0 {
		translated.Capital = make([]string, len(country.Capital))
		for i, c := range country.Capital {
			translated.Capital[i] = models.CapitalName(c, locale)
		}
	}
	return translated
}

// getTranslatedCountries translates an array of countries
func getTranslatedCountries(countries []models.Country, locale string) []models.Country {
	result := make([]models.Country, len(countries))
	for i, country := range countries {
		result[i] = getTranslatedCountry(country, locale)
	}
	return result
}

// generateSessionID returns an id nobody can guess: it is all a request needs
// to play, or to save the points of, a game.
func generateSessionID() string {
	b := make([]byte, 16)
	if _, err := crand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func generateQuestionID() string { return generateSessionID()[:16] }

// ============================================
// Debug/Browse Handlers
// ============================================

type DebugHandler struct{}

// GetAllCountries returns all countries with their data
func (h *DebugHandler) GetAllCountries(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get locale from query parameter or default to "en"
	locale := r.URL.Query().Get("locale")
	if locale == "" {
		locale = "en"
	}

	// Translate country names based on locale
	translatedCountries := getTranslatedCountries(countries, locale)

	// Set cache headers - countries data is static and only changes on rebuild
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=604800") // Cache for 1 week (data only changes on rebuild)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"countries": translatedCountries,
		"total":     len(translatedCountries),
	})
}

// GetCountryGeoJSON returns GeoJSON for a specific country
func (h *DebugHandler) GetCountryGeoJSON(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	cca3 := r.URL.Query().Get("cca3")
	if cca3 == "" {
		http.Error(w, "cca3 parameter required", http.StatusBadRequest)
		return
	}

	geoData, err := data.LoadGeoData(cca3)
	if err != nil {
		http.Error(w, "GeoJSON not found for country: "+cca3, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(geoData)
}

// GetAllGeoJSON returns list of all available GeoJSON country codes
func (h *DebugHandler) GetAllGeoJSON(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Return countries that have GeoJSON data
	countriesWithGeo := []models.Country{}
	for _, country := range countries {
		_, err := data.LoadGeoData(country.CCA3)
		if err == nil {
			countriesWithGeo = append(countriesWithGeo, country)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"countries": countriesWithGeo,
		"total":     len(countriesWithGeo),
	})
}

// GetWorldGeoJSON returns the world GeoJSON data
func (h *DebugHandler) GetWorldGeoJSON(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	worldGeo, err := data.LoadWorldGeoData()
	if err != nil {
		http.Error(w, "Failed to load world GeoJSON: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(worldGeo)
}

// ============================================
// Countries with a map shape
// ============================================

// countriesWithGeoCache caches the list of countries with geo data per region
var (
	countriesWithGeoCache      = make(map[string][]models.Country)
	countriesWithGeoCacheMutex sync.RWMutex
	geoAvailableSet            = make(map[string]bool) // Set of CCA3 codes with geo data
	geoAvailableOnce           sync.Once
)

// countriesWithGeo returns countries that have geo data available (cached)
func countriesWithGeo(region string) []models.Country {
	// Pre-populate list of countries with geo data (once, lazy load on first use)
	geoAvailableOnce.Do(func() {
		// Build set by trying to load geo for each country
		// This will populate the cache as we check
		for _, country := range countries {
			if country.CCA3 != "" {
				_, err := data.LoadGeoData(country.CCA3)
				if err == nil {
					geoAvailableSet[country.CCA3] = true
				}
			}
		}
	})

	// Check cache first
	cacheKey := region
	if cacheKey == "" {
		cacheKey = "World"
	}

	countriesWithGeoCacheMutex.RLock()
	if cached, exists := countriesWithGeoCache[cacheKey]; exists {
		countriesWithGeoCacheMutex.RUnlock()
		return cached
	}
	countriesWithGeoCacheMutex.RUnlock()

	// Build result
	var result []models.Country
	for _, country := range countries {
		if region != "" && region != "World" && country.Region != region {
			continue
		}
		if country.CCA3 != "" && geoAvailableSet[country.CCA3] {
			result = append(result, country)
		}
	}

	// Cache the result
	countriesWithGeoCacheMutex.Lock()
	countriesWithGeoCache[cacheKey] = result
	countriesWithGeoCacheMutex.Unlock()

	return result
}

// ============================================
// Higher Lower Game Handler
// ============================================

type HigherLowerHandler struct{}

type HigherLowerCategory string

const (
	CategoryPopulation HigherLowerCategory = "population"
	CategoryArea       HigherLowerCategory = "area"
	CategoryContinents HigherLowerCategory = "continents"
)

type HigherLowerItem struct {
	Name     string  `json:"name"`
	Value    float64 `json:"value"`
	CCA2     string  `json:"cca2,omitempty"`
	ImageURL string  `json:"imageUrl,omitempty"`
}

// HigherLowerHiddenItem is the right-hand item as sent to the client: no value,
// so the answer can't be read before the player picks higher or lower.
type HigherLowerHiddenItem struct {
	Name     string `json:"name"`
	CCA2     string `json:"cca2,omitempty"`
	ImageURL string `json:"imageUrl,omitempty"`
}

type HigherLowerComparison struct {
	Left       HigherLowerItem       `json:"left"`
	Right      HigherLowerHiddenItem `json:"right"`
	Category   HigherLowerCategory   `json:"category"`
	ValueLabel string                `json:"valueLabel"`
}

type HigherLowerSession struct {
	CreatedAt    time.Time           `json:"-"` // used by the session sweeper
	SessionID    string              `json:"sessionId"`
	Score        int                 `json:"score"`
	HighScore    int                 `json:"highScore"`
	Category     HigherLowerCategory `json:"category"`
	Locale       string              `json:"-"` // User's locale for translations
	CurrentLeft  HigherLowerItem     `json:"-"`
	CurrentRight HigherLowerItem     `json:"-"`
	Used         map[string]bool     `json:"-"`
	GameOver     bool                `json:"gameOver"`
	LastRight    string              `json:"-"` // country judged last, and what we replied
	LastReply    map[string]any      `json:"-"`
}

var (
	higherLowerSessions = make(map[string]*HigherLowerSession)
)

// higherLowerPool lists what can be compared in a category.
func higherLowerPool(category HigherLowerCategory, locale string) []HigherLowerItem {
	pool := []HigherLowerItem{}
	if category == CategoryContinents {
		emojis := map[string]string{"Africa": "🌍", "Americas": "🌎", "Asia": "🌏", "Europe": "🏰", "Oceania": "🏝️"}
		counts := map[string]int{}
		for _, c := range countries {
			if emojis[c.Region] != "" {
				counts[c.Region]++
			}
		}
		for name, n := range counts {
			pool = append(pool, HigherLowerItem{Name: name, Value: float64(n), ImageURL: emojis[name]})
		}
		return pool
	}
	for i := range countries {
		c := &countries[i]
		v := float64(c.Population)
		if category == CategoryArea {
			v = c.Area
		}
		if v > 0 {
			pool = append(pool, HigherLowerItem{Name: c.GetTranslatedName(locale), Value: v, CCA2: c.CCA2, ImageURL: flagURL(c.CCA2)})
		}
	}
	return pool
}

// key identifies an item no matter the language.
func (i HigherLowerItem) key() string {
	if i.CCA2 != "" {
		return i.CCA2
	}
	return i.Name
}

func (h *HigherLowerHandler) StartGame(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Category string `json:"category"`
		Locale   string `json:"locale"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		req.Category = "population" // default
	}

	category := HigherLowerCategory(req.Category)
	if category != CategoryPopulation && category != CategoryArea && category != CategoryContinents {
		category = CategoryPopulation
	}

	// Default to English if locale not provided
	locale := req.Locale
	if locale == "" {
		locale = "en"
	}

	sessionID := generateSessionID()
	session := &HigherLowerSession{
		CreatedAt: time.Now(),
		SessionID: sessionID,
		Score:     0,
		HighScore: 0,
		Category:  category,
		Locale:    locale,
		Used:      make(map[string]bool),
		GameOver:  false,
	}
	makeRoom(higherLowerSessions)
	higherLowerSessions[sessionID] = session

	comparison := generateHigherLowerComparison(session, locale)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"sessionId":  sessionID,
		"comparison": comparison,
		"score":      session.Score,
		"highScore":  session.HighScore,
	})
}

func (h *HigherLowerHandler) SubmitAnswer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		SessionID string `json:"sessionId"`
		Answer    string `json:"answer"` // "higher" or "lower"
		Right     string `json:"right"`  // cca2 of the country being judged
		Locale    string `json:"locale"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	session, exists := higherLowerSessions[req.SessionID]
	if !exists {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}

	// Update locale if provided
	locale := req.Locale
	if locale == "" {
		locale = session.Locale
	}
	if locale == "" {
		locale = "en"
	}
	session.Locale = locale

	// Sent again because the first reply got lost.
	if req.Right != "" && req.Right == session.LastRight {
		writeJSON(w, http.StatusOK, session.LastReply)
		return
	}

	if session.GameOver {
		http.Error(w, "Game is over", http.StatusBadRequest)
		return
	}

	// Determine if answer is correct
	leftValue := session.CurrentLeft.Value
	rightValue := session.CurrentRight.Value

	var correct bool
	switch req.Answer {
	case "higher":
		correct = rightValue >= leftValue
	case "lower":
		correct = rightValue <= leftValue
	default:
		http.Error(w, "Invalid answer", http.StatusBadRequest)
		return
	}

	answered := session.CurrentRight.CCA2
	var nextComparison *HigherLowerComparison
	if correct {
		session.Score++
		if session.Score > session.HighScore {
			session.HighScore = session.Score
		}
		// Move right to left and generate new right
		session.CurrentLeft = session.CurrentRight
		nextComparison = generateHigherLowerComparison(session, locale)
	} else {
		session.GameOver = true
	}

	response := map[string]interface{}{
		"correct":    correct,
		"leftValue":  leftValue,
		"rightValue": rightValue,
		"score":      session.Score,
		"highScore":  session.HighScore,
		"gameOver":   session.GameOver,
	}

	if nextComparison != nil {
		response["nextComparison"] = nextComparison
	}
	session.LastRight, session.LastReply = answered, response

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (h *HigherLowerHandler) GetScore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sessionID := r.URL.Query().Get("sessionId")
	if sessionID == "" {
		http.Error(w, "Session ID required", http.StatusBadRequest)
		return
	}

	session, exists := higherLowerSessions[sessionID]
	if !exists {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"score":     session.Score,
		"highScore": session.HighScore,
		"gameOver":  session.GameOver,
	})
}

func generateHigherLowerComparison(session *HigherLowerSession, locale string) *HigherLowerComparison {
	pool := higherLowerPool(session.Category, locale)
	next := func() HigherLowerItem {
		for round := 0; round < 2; round++ {
			for _, i := range rand.Perm(len(pool)) {
				k := pool[i].key()
				if !session.Used[k] && k != session.CurrentLeft.key() {
					session.Used[k] = true
					return pool[i]
				}
			}
			session.Used = map[string]bool{} // everything was shown: start over
		}
		return HigherLowerItem{}
	}
	if session.CurrentLeft.Name == "" {
		session.CurrentLeft = next()
	}
	for _, item := range pool { // the language may have changed
		if item.key() == session.CurrentLeft.key() {
			session.CurrentLeft.Name = item.Name
		}
	}
	session.CurrentRight = next()

	label := map[HigherLowerCategory]string{CategoryPopulation: "population", CategoryArea: "km² area", CategoryContinents: "countries"}
	right := session.CurrentRight
	return &HigherLowerComparison{
		Left:       session.CurrentLeft,
		Right:      HigherLowerHiddenItem{Name: right.Name, CCA2: right.CCA2, ImageURL: right.ImageURL},
		Category:   session.Category,
		ValueLabel: label[session.Category],
	}
}

// Worldle game handler
type WorldleGameHandler struct{}

type WorldleSession struct {
	CreatedAt time.Time `json:"-"` // used by the session sweeper
	SessionID string
	Locale    string // User's locale for translations
	Logic     *guessing.Logic
}

var (
	worldleSessions = make(map[string]*WorldleSession)
)

func (h *WorldleGameHandler) StartGame(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Locale string `json:"locale"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		// If no body, use default locale
		req.Locale = "en"
	}

	// Default to English if locale not provided
	locale := req.Locale
	if locale == "" {
		locale = "en"
	}

	// Filter countries (all countries available for worldle)
	filteredCountries := countries

	if len(filteredCountries) == 0 {
		http.Error(w, "No countries available", http.StatusBadRequest)
		return
	}

	// Create game logic instance
	gameLogic := guessing.NewLogic(filteredCountries)
	if err := gameLogic.NewGame(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Create session
	sessionID := generateSessionID()
	session := &WorldleSession{
		CreatedAt: time.Now(),
		SessionID: sessionID,
		Locale:    locale,
		Logic:     gameLogic,
	}
	makeRoom(worldleSessions)
	worldleSessions[sessionID] = session

	state := gameLogic.GetState()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"sessionId":  sessionID,
		"guessCount": len(state.Guesses),
		"isComplete": state.IsComplete,
	})
}

func (h *WorldleGameHandler) SubmitGuess(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		SessionID   string `json:"sessionId"`
		CountryName string `json:"countryName"`
		Locale      string `json:"locale"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	session, exists := worldleSessions[req.SessionID]
	if !exists {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}

	// Update locale if provided
	locale := req.Locale
	if locale == "" {
		locale = session.Locale
	}
	if locale == "" {
		locale = "en"
	}
	session.Locale = locale

	// Make guess using game logic
	result, err := session.Logic.MakeGuess(req.CountryName, locale)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if !result.IsValidGuess {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"isValidGuess": false,
			"repeated":     result.Repeated,
			"error":        result.Error,
		})
		return
	}

	// Build response with guess entry details
	response := map[string]interface{}{
		"isValidGuess": result.IsValidGuess,
		"isCorrect":    result.IsCorrect,
		"guessCount":   result.GuessCount,
		"isComplete":   result.IsCorrect,
		"guessEntry": map[string]interface{}{
			"country": map[string]interface{}{
				"cca2":       result.GuessEntry.Country.CCA2,
				"name":       result.GuessEntry.Country.GetTranslatedName(locale),
				"flagUrl":    "/assets/twemoji_flags_cca2/" + result.GuessEntry.Country.CCA2 + ".svg",
				"continent":  result.GuessEntry.Continent,
				"population": result.GuessEntry.Country.Population,
				"area":       result.GuessEntry.Country.Area,
			},
			"isCorrect":        result.GuessEntry.IsCorrect,
			"continent":        result.GuessEntry.Continent,
			"continentCorrect": result.GuessEntry.ContinentCorrect,
			"population": map[string]interface{}{
				"value":     result.GuessEntry.Population.Value,
				"direction": result.GuessEntry.Population.Direction,
				"proximity": result.GuessEntry.Population.Proximity,
			},
			"area": map[string]interface{}{
				"value":     result.GuessEntry.Area.Value,
				"direction": result.GuessEntry.Area.Direction,
				"proximity": result.GuessEntry.Area.Proximity,
			},
		},
	}

	// Only reveal correct country if guess is correct
	if result.IsCorrect && result.CorrectCountry != nil {
		response["correctCountry"] = map[string]interface{}{
			"cca2":    result.CorrectCountry.CCA2,
			"name":    result.CorrectCountry.GetTranslatedName(locale),
			"flagUrl": "/assets/twemoji_flags_cca2/" + result.CorrectCountry.CCA2 + ".svg",
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// GiveUp ends the game and reveals the country.
func (h *WorldleGameHandler) GiveUp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		Locale    string `json:"locale"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	session := worldleSessions[req.SessionID]
	if session == nil {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}
	if err := session.Logic.GiveUp(); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	c := session.Logic.GetState().CurrentCountry
	writeJSON(w, http.StatusOK, map[string]any{
		"isComplete": true,
		"guessCount": len(session.Logic.GetState().Guesses),
		"correctCountry": map[string]any{
			"cca2": c.CCA2, "name": c.GetTranslatedName(orEnglish(req.Locale)), "flagUrl": flagURL(c.CCA2),
		},
	})
}

func (h *WorldleGameHandler) GetState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sessionID := r.URL.Query().Get("sessionId")
	if sessionID == "" {
		http.Error(w, "Session ID required", http.StatusBadRequest)
		return
	}

	session, exists := worldleSessions[sessionID]
	if !exists {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}

	// Get locale from query parameter
	locale := r.URL.Query().Get("locale")
	if locale == "" {
		locale = session.Locale
	}
	if locale == "" {
		locale = "en"
	}
	session.Locale = locale

	state := session.Logic.GetState()

	// Build guesses array for response
	guesses := []map[string]interface{}{}
	for _, guessEntry := range state.Guesses {
		guesses = append(guesses, map[string]interface{}{
			"country": map[string]interface{}{
				"cca2":       guessEntry.Country.CCA2,
				"name":       guessEntry.Country.GetTranslatedName(locale),
				"flagUrl":    "/assets/twemoji_flags_cca2/" + guessEntry.Country.CCA2 + ".svg",
				"continent":  guessEntry.Continent,
				"population": guessEntry.Country.Population,
				"area":       guessEntry.Country.Area,
			},
			"isCorrect":        guessEntry.IsCorrect,
			"continent":        guessEntry.Continent,
			"continentCorrect": guessEntry.ContinentCorrect,
			"population": map[string]interface{}{
				"value":     guessEntry.Population.Value,
				"direction": guessEntry.Population.Direction,
				"proximity": guessEntry.Population.Proximity,
			},
			"area": map[string]interface{}{
				"value":     guessEntry.Area.Value,
				"direction": guessEntry.Area.Direction,
				"proximity": guessEntry.Area.Proximity,
			},
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"sessionId":  sessionID,
		"guesses":    guesses,
		"guessCount": len(state.Guesses),
		"isComplete": state.IsComplete,
	})
}

// Facts game handler
type FactsGameHandler struct{}

const factsRounds = 5

type FactsGameSession struct {
	CreatedAt time.Time `json:"-"` // used by the session sweeper
	SessionID string
	Locale    string // User's locale for translations
	Logic     *facts.Logic
}

var (
	factsGameSessions = make(map[string]*FactsGameSession)
)

func (h *FactsGameHandler) StartGame(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Locale string `json:"locale"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		// If no body, use default locale
		req.Locale = "en"
	}

	// Default to English if locale not provided
	locale := req.Locale
	if locale == "" {
		locale = "en"
	}

	// Create game logic instance
	gameLogic := facts.NewLogic(countries, factsData, factsRounds)
	if err := gameLogic.NewRound(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Get first fact
	currentFact, err := gameLogic.GetCurrentFact()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Create session
	sessionID := generateSessionID()
	session := &FactsGameSession{
		CreatedAt: time.Now(),
		SessionID: sessionID,
		Locale:    locale,
		Logic:     gameLogic,
	}
	makeRoom(factsGameSessions)
	factsGameSessions[sessionID] = session

	state := gameLogic.GetState()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"sessionId":   sessionID,
		"currentFact": data.FactIn(currentFact, locale),
		"factNumber":  state.CurrentFact,
		"triesLeft":   state.TriesLeft,
		"score":       state.Score,
		"total":       state.Total,
		"isComplete":  state.IsComplete,
	})
}

func (h *FactsGameHandler) SubmitGuess(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		SessionID   string `json:"sessionId"`
		CountryName string `json:"countryName"`
		Locale      string `json:"locale"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	session, exists := factsGameSessions[req.SessionID]
	if !exists {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}

	// Update locale if provided
	locale := req.Locale
	if locale == "" {
		locale = session.Locale
	}
	if locale == "" {
		locale = "en"
	}
	session.Locale = locale

	// Make guess using game logic
	result, err := session.Logic.MakeGuess(req.CountryName, locale)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// If guess is invalid (country not found), return error immediately
	if !result.IsValidGuess {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"isValidGuess": false,
			"repeated":     result.Repeated,
			"error":        result.Error,
		})
		return
	}

	// Build guess history with formatted facts
	// Each entry corresponds to a guess, and each guess reveals a new fact
	// Entry 0 = guess 1 (fact 1), entry 1 = guess 2 (fact 2), etc.
	guessHistory := []map[string]interface{}{}
	for i, entry := range result.GuessHistory {
		var factText string
		if entry.Fact != "" {
			factText = data.FactIn(entry.Fact, locale)
		}

		// Determine if this guess was correct
		// The last entry is correct if result.IsCorrect is true
		// Previous entries are all wrong (they didn't match)
		isEntryCorrect := result.IsCorrect && i == len(result.GuessHistory)-1

		// Find country from guess string (skip if guess is "Skip")
		var countryInfo map[string]interface{}
		if strings.ToLower(strings.TrimSpace(entry.Guess)) != "skip" {
			if matched := utils.FindCountryByGuess(entry.Guess, locale, countries); matched != nil {
				countryInfo = map[string]interface{}{
					"cca2":    matched.CCA2,
					"name":    matched.GetTranslatedName(locale),
					"flagUrl": "/assets/twemoji_flags_cca2/" + matched.CCA2 + ".svg",
				}
			}
		}

		entryMap := map[string]interface{}{
			"guess":     entry.Guess,
			"fact":      factText,
			"isCorrect": isEntryCorrect,
		}
		if countryInfo != nil {
			entryMap["country"] = countryInfo
		}

		guessHistory = append(guessHistory, entryMap)
	}

	// Get next fact if wrong guess and tries left
	var nextFact string
	var nextFactNumber int
	if !result.IsCorrect && result.TriesLeft > 0 {
		fact, err := session.Logic.GetCurrentFact()
		if err == nil {
			state := session.Logic.GetState()
			nextFactNumber = state.CurrentFact
			nextFact = data.FactIn(fact, locale)
		}
	}

	// Build response
	response := map[string]interface{}{
		"isCorrect":    result.IsCorrect,
		"triesLeft":    result.TriesLeft,
		"score":        result.Score,
		"total":        result.Total,
		"isComplete":   result.IsComplete,
		"guessHistory": guessHistory,
		"nextFact":     nextFact,
		"factNumber":   nextFactNumber,
	}

	// Only reveal correct country if correct or game over
	if result.IsCorrect && result.CorrectCountry != nil {
		response["correctCountry"] = map[string]interface{}{
			"cca2":    result.CorrectCountry.CCA2,
			"name":    result.CorrectCountry.GetTranslatedName(locale),
			"flagUrl": "/assets/twemoji_flags_cca2/" + result.CorrectCountry.CCA2 + ".svg",
		}
	} else if result.TriesLeft == 0 && result.CorrectCountry != nil {
		// Game over - reveal answer
		response["correctCountry"] = map[string]interface{}{
			"cca2":    result.CorrectCountry.CCA2,
			"name":    result.CorrectCountry.GetTranslatedName(locale),
			"flagUrl": "/assets/twemoji_flags_cca2/" + result.CorrectCountry.CCA2 + ".svg",
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (h *FactsGameHandler) NextRound(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		SessionID string `json:"sessionId"`
		Locale    string `json:"locale"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	session, exists := factsGameSessions[req.SessionID]
	if !exists {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}

	locale := req.Locale
	if locale == "" {
		locale = session.Locale
	}
	session.Locale = locale

	// Start a new round. When one is already in play (the last reply got lost, or
	// the player changed the language), send its fact again.
	currentFact := session.Logic.GetState().CurrentFactText
	if err := session.Logic.NewRound(); err == nil {
		if currentFact, err = session.Logic.GetCurrentFact(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	} else if err != facts.ErrRoundNotOver && err != facts.ErrGameComplete {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	state := session.Logic.GetState()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"sessionId":   req.SessionID,
		"currentFact": data.FactIn(currentFact, locale),
		"factNumber":  state.CurrentFact,
		"triesLeft":   state.TriesLeft,
		"score":       state.Score,
		"total":       state.Total,
		"isComplete":  state.IsComplete,
	})
}

func (h *FactsGameHandler) Skip(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		SessionID string `json:"sessionId"`
		Locale    string `json:"locale"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	session, exists := factsGameSessions[req.SessionID]
	if !exists {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}

	// Update locale if provided
	locale := req.Locale
	if locale == "" {
		locale = session.Locale
	}
	if locale == "" {
		locale = "en"
	}
	session.Locale = locale

	// Skip current round
	result, err := session.Logic.Skip()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Build guess history with formatted facts
	guessHistory := []map[string]interface{}{}
	for _, entry := range result.GuessHistory {
		var factText string
		if entry.Fact != "" {
			factText = data.FactIn(entry.Fact, locale)
		}

		// Skip entries are not correct
		isEntryCorrect := false

		// Find country from guess string (skip if guess is "Skip")
		var countryInfo map[string]interface{}
		if strings.ToLower(strings.TrimSpace(entry.Guess)) != "skip" {
			if matched := utils.FindCountryByGuess(entry.Guess, locale, countries); matched != nil {
				countryInfo = map[string]interface{}{
					"cca2":    matched.CCA2,
					"name":    matched.GetTranslatedName(locale),
					"flagUrl": "/assets/twemoji_flags_cca2/" + matched.CCA2 + ".svg",
				}
			}
		}

		entryMap := map[string]interface{}{
			"guess":     entry.Guess,
			"fact":      factText,
			"isCorrect": isEntryCorrect,
		}
		if countryInfo != nil {
			entryMap["country"] = countryInfo
		}

		guessHistory = append(guessHistory, entryMap)
	}

	// Build response - same format as SubmitGuess when triesLeft = 0
	response := map[string]interface{}{
		"isCorrect":    false,
		"triesLeft":    0,
		"score":        result.Score,
		"total":        result.Total,
		"isComplete":   result.IsComplete,
		"guessHistory": guessHistory,
	}

	// Reveal correct country
	if result.CorrectCountry != nil {
		response["correctCountry"] = map[string]interface{}{
			"cca2":    result.CorrectCountry.CCA2,
			"name":    result.CorrectCountry.GetTranslatedName(locale),
			"flagUrl": "/assets/twemoji_flags_cca2/" + result.CorrectCountry.CCA2 + ".svg",
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}
