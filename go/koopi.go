package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// main constants
const (
	HTML_CACHE  = "../cache"
	IMAGE_CACHE = "../images"

	INPUT_CSV   = "scrape.csv"
	OUTPUT_CSV  = "koopi.csv"
	OUTPUT_JSON = "koopi.json"

	KOOPI_HOME_URL   = "https://www.kupi.cz"
	KOOPI_IMAGE_URL  = "https://img.kupi.cz"
	KOOPI_SEARCH_URL = "https://www.kupi.cz/hledej?f="
	KOOPI_SUBPAGE    = "&page="

	LOCK_FILE          = "/tmp/koopi.lock"
	LOCK_FILE_DURATION = time.Hour

	MAX_THREADS       = 9
	MAX_SCRAPED_GOODS = 1000
	SLEEP_RANDOM_MS   = 25000
	SLEEP_STATIC_MS   = 9785
	REQ_TIMEOUT       = 10 * time.Second
)

// Goods struct
type Goods struct {
	Category     string
	Query        string
	Name         string
	Price        string
	PricePerUnit string
	Discount     string
	Note         string
	Club         string
	Volume       string
	Market       string
	Validity     string
	Url          string
	ImageUrl     string
	Sub          string
	ScrapedAt    string
}

// User Agents
var UserAgents = []string{
	"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Mobile Safari/537.36",
	"Mozilla/5.0 (Linux; Android 10; LM-Q720) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/116.0.0.0 Mobile Safari/537.36",
	"Mozilla/5.0 (Linux; Android 11; CPH2251) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/116.0.0.0 Mobile Safari/537.36",
	"Mozilla/5.0 (Linux; Android 12; SM-A525F) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/117.0.0.0 Mobile Safari/537.36",
	"Mozilla/5.0 (Linux; Android 12; V2134) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/116.0.0.0 Mobile Safari/537.36",
	"Mozilla/5.0 (Linux; Android 13; M2101K6G) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/116.0.0.0 Mobile Safari/537.36",
	"Mozilla/5.0 (Linux; Android 13; SM-G991U) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/117.0.0.0 Mobile Safari/537.36",
	"Mozilla/5.0 (Linux; Android 13; SM-S908E) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/116.0.0.0 Mobile Safari/537.36",
	"Mozilla/5.0 (Linux; Android 14; Pixel 8 Pro) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/119.0.0.0 Mobile Safari/537.36",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/119.0.6045.159 Safari/537.36",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/78.0.3904.108 Safari/537.36",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/80.0.3987.149 Safari/537.36",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/90.0.4430.85 Safari/537.36",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/94.0.4606.81 Safari/537.36",
	"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36",
	"Mozilla/5.0 (X11; Ubuntu; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/121.0.6167.85 Safari/537.36",
	"Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:120.0.1) Gecko/20100101 Firefox/120.0.1",
	"Mozilla/5.0 (iPad; CPU OS 16_7_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.6 Mobile/15E148 Safari/604.1",
	"Mozilla/5.0 (iPad; CPU OS 17_0_3 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0.1 Mobile/15E148 Safari/604.1",
	"Mozilla/5.0 (iPhone; CPU iPhone OS 13_2_3 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/13.0.3 Mobile/15E148 Safari/604.1",
	"Mozilla/5.0 (iPhone; CPU iPhone OS 15_7_9 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/15.6.5 Mobile/15E148 Safari/604.1",
	"Mozilla/5.0 (iPhone; CPU iPhone OS 16_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) FxiOS/118.0 Mobile/15E148 Safari/605.1.15",
	"Mozilla/5.0 (iPhone; CPU iPhone OS 16_6_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.6 Mobile/15E148 Safari/604.1",
	"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0_3 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0.1 Mobile/15E148 Safari/604.1",
}

// xterm cli colors
const (
	ColorReset  = "\033[0m"
	ColorBold   = "\033[1m"
	ColorDim    = "\033[2m"
	ColorUnder  = "\033[4m"
	ColorBlink  = "\033[5m"
	ColorRev    = "\033[7m"
	ColorHidden = "\033[8m"
	ColorRed    = "\033[31m"
	ColorGreen  = "\033[32m"
	ColorYellow = "\033[33m"
	ColorBlue   = "\033[34m"
	ColorPurple = "\033[35m"
	ColorCyan   = "\033[36m"
	ColorWhite  = "\033[37m"
)

// goods: name fixes
var nameFixes = []struct {
	old string
	new string
}{
	{"-", "\u2011"},
	{" 0% tuku", " 0\u202F%\u202Ftuku"},
	{"Chlébík", "Chlebík"},
	{"Krupavé", "Křupavé"},
}

// goods: note fixes
var noteFixes = []struct {
	old string
	new string
}{
	{" & ", "&"},
	{" + ", " +"},
	{" - ", "-"},
	{" \u0026 ", "\u0026"},
	{"-", "\u2011"},
	{"0g", "0\u202Fg"},
	{"1 + 1", "1+1"},
	{"4 + 2", "4+2"},
	{"6 7 edice", "edice Skrilla"},
	{"KEG 15l", "KEG 15\u202Fl"},
	{"+ krýgl", "+krýgl"},
	{"+ šála", "+šála"},
	{"láhev", "lahev"},
	{"láhve", "lahve"},
	{"max ", "max. "},
	{"metr,", "metr piv,"},
	{"pet lahev", "PET lahev"},
	{"vybrané druhy", "různé druhy"},
	{"záloha na lahev", "záloha"},
	{"záloha na lahve", "záloha"},
}

// goods: rejected by Name + Volume
var rejectedGoods = []struct {
	Name   string
	Volume string
}{
	{"Panenka", "1 ks"},
}

// rate limiter token bucket
var rateLimiter chan struct{}

// various RegExs
var (
	// předložky a spojky
	rePreps = regexp.MustCompile(`(?i)(^|[\s])([svzkaiou])\s+`)
	// číslo + mezera + jednotka
	reUnits = regexp.MustCompile(`(\d+)\s+(g|kg|ml|l|ks)\b`)
	// datum v minulosti
	rePastDate = regexp.MustCompile(`\D*(\d{1,2})\.\s*(\d{1,2})\.`)
	// datum v budoucnosti
	reFutureDate = regexp.MustCompile(`\D*(\d+)\.\s*(\d+)\.`)
	// non-alphanumeric
	nonAlphanumeric = regexp.MustCompile("[^a-z0-9]+")
	// bones
	regaz = regexp.MustCompile(`[^a-z\s]+`)
)

// markets: ignore strings
var blockedMarkets = []string{
	"auto kelly",
	"barvy a laky",
	"baumax",
	"benu lékárna",
	"dm drogerie",
	"dr. max",
	"jysk",
	"möbelix",
	"obi",
	"pharmapoint",
	"rossmann drogerie",
	"ráj drogerie",
	"sconto nábytek",
	"teta drogerie",
	"v.h.v. s.r.o.",
	"vyplatíse",
	"šlak drogerie",
}

// goods: ignore strings
var blockedGoods = []string{
	"alverde",
	"ananasovník",
	"bambucké",
	"barbie",
	"bazénová",
	"bazénový",
	"březová voda",
	"collagen",
	"coolant",
	"corega",
	"cry babies",
	"curver",
	"demon hunters",
	"dermacol",
	"desková hra",
	"disney",
	"diva squad",
	"do myčky",
	"dollhouse",
	"doplněk stravy",
	"dreameez",
	"emmi",
	"energizer",
	"esmara",
	"express menu",
	"filtr",
	"finish",
	"fixodent",
	"foie gras",
	"formičky",
	"gimcat",
	"girlz",
	"high",
	"hnojivo",
	"holení",
	"huggies",
	"ideenwelt",
	"interaktivní",
	"jídelní set",
	"kabrioletu",
	"kappruet",
	"kapradina",
	"kapradiny",
	"kartáček",
	"keřík",
	"kid land",
	"kidland",
	"kolekce",
	"kolínská",
	"komoda",
	"konkor",
	"kopretina",
	"kopretiny",
	"koupele",
	"kočárkem",
	"krmivo pro",
	"kráječ",
	"křeslo",
	"křídly",
	"křídy",
	"lepidlo",
	"lis na",
	"louskáček",
	"lupilu",
	"mast",
	"masážní",
	"matrace",
	"mattel",
	"menu box",
	"micelární",
	"mluvící",
	"motorový",
	"měděná",
	"na vlasy",
	"na zuby",
	"napařovač",
	"nikotinové",
	"nosní",
	"obývací stěna",
	"okrasná",
	"olej dětský",
	"olej měsíčkový kojenecký",
	"olejové barvy",
	"palma",
	"pamlsky",
	"pampers",
	"panasonic",
	"pantene",
	"parfem",
	"parfém",
	"parkside",
	"pastely",
	"krabice",
	"paštika pro kočky",
	"paštika pro psy",
	"pedigree",
	"pistole",
	"pivoňka",
	"pivoňky",
	"pleť",
	"plot",
	"poké grande",
	"postel",
	"přikrývka",
	"radiátor",
	"razítko",
	"rohožka",
	"rostoucí vejce",
	"rty",
	"rtěnka",
	"rybářská sada",
	"růžová voda",
	"sazenice",
	"schwarzkopf",
	"se zvukem",
	"severochema",
	"shell",
	"silikon",
	"silvercrest",
	"sklenice",
	"sparkle",
	"společenská hra",
	"stojánková baterie",
	"substrát",
	"svíčky",
	"sůl koupelová",
	"sůl posypová",
	"škrob tekutý",
	"tablety",
	"tescoma",
	"textilní panenka",
	"thermaxx",
	"toaletní",
	"tyčinky vatové",
	"tělo",
	"varta",
	"velká ségra",
	"vitamín",
	"vlasová voda",
	"vodafone",
	"vodárna",
	"vonné oleje",
	"vonné tyčinky",
	"vykrajovátka",
	"včetně kufříku",
	"včetně příslušenství",
	"whiskas",
	"zdravá zahrada",
	"zimní edice",
	"zubní",
	"zuby",
	"zuru",
	"úklid",
	"ústní",
	"česání",
	"čistič",
	"řasenka",
	"škrobenka",
	"šťouchadlo",
}

// shouldRejectGoods - reject goods by rules
func shouldRejectGoods(g Goods) bool {
	for _, rule := range rejectedGoods {
		if rule.Name != "" && g.Name != rule.Name {
			continue
		}
		if rule.Volume != "" && g.Volume != rule.Volume {
			continue
		}
		return true
	}
	return false
}

// getBone - get string bones
func getBone(s string) string {
	s = removeDiacritics(strings.ToLower(s))
	s = regaz.ReplaceAllString(s, "")
	words := strings.Fields(s)
	limit := min(len(words), 3)
	return strings.Join(words[:limit], " ")
}

// remove diacritics - remove diacritics from strings
func removeDiacritics(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	result, _, _ := transform.String(t, s)
	return result
}

// normalizeCzechString - normalize Czech strings for comparison
func normalizeCzechString(s string) string {
	s = strings.ToLower(s)
	s = removeDiacritics(s)
	s = nonAlphanumeric.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	return s
}

// typoFix - fix spaces into non-breakable spaces
func typoFix(s string) string {
	s = rePreps.ReplaceAllString(s, "$1$2\u202F")
	s = reUnits.ReplaceAllString(s, "$1\u202F$2")
	return s
}

// deduplicateGoods - deduplicate scraped goods
func deduplicateGoods(scrapedGoods []Goods) []Goods {
	uniqueGoodsMap := make(map[string]Goods)
	for _, good := range scrapedGoods {

		normalizedNote := normalizeCzechString(good.Note)

		key := good.Name +
			good.Price +
			good.PricePerUnit +
			normalizedNote + // apply normalization
			good.Club +
			good.Volume +
			good.Market +
			good.Validity

		uniqueGoodsMap[key] = good
	}
	var finalGoods []Goods
	for _, good := range uniqueGoodsMap {
		finalGoods = append(finalGoods, good)
	}
	return finalGoods
}

// check the app lock / create new lock - if it's locked, return false
func checkLock() bool {
	pid := os.Getpid()

	// 1. read the lock
	content, err := os.ReadFile(LOCK_FILE)
	if err == nil {
		fileInfo, _ := os.Stat(LOCK_FILE)

		// A. check lock age
		if time.Since(fileInfo.ModTime()) > LOCK_FILE_DURATION {
			// Soubor je starší než LOCK_DURATION (1 hodina) -> Předpokládáme Zombie Lock. Smažeme jej a vytvoříme nový.
			fmt.Printf("🔒 Lock file %s found but is too old (modified %s). Deleting old lock.\n", LOCK_FILE, fileInfo.ModTime().Format(time.RFC3339))
			if err := os.Remove(LOCK_FILE); err != nil {
				fmt.Printf("🚨 ERROR: failed to remove old lock file: %v\n", err)
				return false
			}
		} else {
			// B. lock is new - check the content
			lockedPID, parseErr := strconv.Atoi(string(content))
			if parseErr == nil && isProcessRunning(lockedPID) {
				if lockedPID == pid {
					// lock is ours - theoretical situation
					fmt.Printf("⚠️ WARNING: lock file %s exists and contains current PID. Proceeding.\n", LOCK_FILE)
					return true
				}
				// lock is not ours
				fmt.Printf("❌ ABORT: lock file %s found for active PID %d. Run aborted.\n", LOCK_FILE, lockedPID)
				return false
			}
			// C. lock exists, but is invalid
			fmt.Printf("⚠️ WARNING: lock file %s exists but PID %d not running (or invalid). Overwriting.\n", LOCK_FILE, lockedPID)
		}
	}

	// 2. make a new lock
	fmt.Printf("🔒️ new lock file %s with PID %d\n", LOCK_FILE, pid)
	if err := os.WriteFile(LOCK_FILE, []byte(strconv.Itoa(pid)), 0644); err != nil {
		fmt.Printf("🚨 ERROR: failed to create lock file: %v\n", err)
		return false
	}
	return true
}

// unlock the app lock
func unlockLock() {
	pid := os.Getpid()
	content, err := os.ReadFile(LOCK_FILE)
	if err == nil && strconv.Itoa(pid) == string(content) {
		if err := os.Remove(LOCK_FILE); err != nil {
			fmt.Printf("🚨 ERROR: failed to remove lock file %s: %v\n", LOCK_FILE, err)
		} else {
			fmt.Printf("🔓️ lock file %s removed\n\n", LOCK_FILE)
		}
	} else if err != nil && !os.IsNotExist(err) {
		fmt.Printf("🚨 ERROR: failed to read lock file for verification: %v\n", err)
	} else {
		fmt.Printf("⚠️ WARNING: could not verify/remove lock file %s (file not found or content mismatch).\n", LOCK_FILE)
	}
}

// isProcessRunning - helper function for the process existence
func isProcessRunning(pid int) bool {
	return syscall.Kill(pid, syscall.Signal(0)) == nil
}

// isForbidden - helper function to check if product name contains forbidden strings
func isForbidden(name string, forbidden []string) bool {
	lowerName := strings.ToLower(name)
	for _, s := range forbidden {
		if strings.Contains(lowerName, s) {
			return true
		}
	}
	return false
}

// sanitizeString - helper function to remove spaces and newlines
func sanitizeString(s string) string {
	fields := strings.Fields(s)
	return strings.Join(fields, " ")
}

// extractGoodsFromHtml - extract data from HTML
func extractGoodsFromHtml(doc *goquery.Document, category string, query string, scrapedAt string) []Goods {
	var goods []Goods
	doc.Find("div.group_discounts").Each(func(i int, s *goquery.Selection) {

		// ignore .notactive
		if s.HasClass("notactive") {
			return
		}

		// extract general product info once per group
		nameSelection := s.Find("div.product_name h2 a")
		productName := strings.TrimSpace(nameSelection.Text())
		productName = sanitizeString(productName)

		// skip forbidden goods
		if isForbidden(productName, blockedGoods) {
			return
		}

		productUrl, _ := nameSelection.Attr("href")
		if !strings.HasPrefix(productUrl, "http") {
			productUrl = KOOPI_HOME_URL + productUrl
		}

		imgSelection := s.Find("div.product_image a img")
		productImageUrl, _ := imgSelection.Attr("data-src")
		if !strings.HasPrefix(productImageUrl, "http") {
			productImageUrl = KOOPI_IMAGE_URL + productImageUrl
		}

		// iterate through each specific offer within the product group
		s.Find(".discount_row").Each(func(j int, offer *goquery.Selection) {
			var newGoods Goods
			newGoods.Category = category
			newGoods.Query = query
			newGoods.ScrapedAt = scrapedAt
			newGoods.Name = productName
			newGoods.Url = productUrl
			newGoods.ImageUrl = productImageUrl

			// name
			for _, fix := range nameFixes {
				newGoods.Name = strings.ReplaceAll(newGoods.Name, fix.old, fix.new)
			}

			// price
			newGoods.Price = strings.TrimSpace(offer.Find(".discount_price_value").Text())

			// price per unit
			newGoods.PricePerUnit = strings.TrimSpace(offer.Find(".price_per_unit").Text())

			// discounts
			newGoods.Discount = strings.TrimSpace(offer.Find(".discount_percentage").Text())
			newGoods.Discount = strings.ReplaceAll(newGoods.Discount, "–", "-")
			newGoods.Discount = strings.ReplaceAll(newGoods.Discount, "\u00A0", "\u202F")
			newGoods.Discount = strings.TrimSpace(newGoods.Discount)

			// volumes
			newGoods.Volume = strings.TrimSpace(offer.Find(".discount_amount").Text())
			newGoods.Volume = strings.TrimPrefix(newGoods.Volume, "/")
			newGoods.Volume = strings.TrimSpace(newGoods.Volume)
			newGoods.Volume = strings.ReplaceAll(newGoods.Volume, ".", ",")
			if newGoods.Volume == "" {
				newGoods.Volume = "?" // no volume specified
			}

			// !!! focking specials to be rejected
			if shouldRejectGoods(newGoods) {
				return
			}

			// notes
			newGoods.Note = strings.TrimSpace(offer.Find(".discount_note").Text())
			newGoods.Note = sanitizeString(newGoods.Note)
			newGoods.Note = typoFix(newGoods.Note)
			for _, fix := range noteFixes {
				newGoods.Note = strings.ReplaceAll(newGoods.Note, fix.old, fix.new)
			}
			// skip forbidden goods
			if isForbidden(newGoods.Note, blockedGoods) {
				return
			}

			// clubs
			newGoods.Club = strings.TrimSpace(offer.Find(".discounts_club").Text())
			newGoods.Club = sanitizeString(newGoods.Club)
			newGoods.Club = strings.ToLower(newGoods.Club)
			newGoods.Club = strings.ReplaceAll(newGoods.Club, "platí pro členy klubu", "🪪 pro členy klubu")
			newGoods.Club = strings.ReplaceAll(newGoods.Club, "cena s aplikací lidl plus", "📱 app Lidl Plus")
			newGoods.Club = strings.ReplaceAll(newGoods.Club, "cena s kaufland card xtra", "💳️ XTRA Card")
			newGoods.Club = sanitizeString(newGoods.Club)

			// validity
			newGoods.Validity = strings.TrimSpace(offer.Find(".discounts_validity").Text())
			newGoods.Validity = strings.TrimPrefix(newGoods.Validity, "v ")
			newGoods.Validity = sanitizeString(newGoods.Validity)
			newGoods.Validity = strings.ReplaceAll(newGoods.Validity, "platí do", "do")

			// markets
			newGoods.Market = strings.TrimSpace(offer.Find(".discounts_shop_name a span").Text())
			newGoods.Market = strings.ReplaceAll(newGoods.Market, "&", "and")
			newGoods.Market = sanitizeString(newGoods.Market)
			newGoods.Market = strings.ReplaceAll(newGoods.Market, "Albert supermarket", "Albert")

			// skip forbidden markets
			if isForbidden(newGoods.Market, blockedMarkets) {
				return
			}

			// add Sub based on Note
			if strings.Contains(newGoods.Note, "zálohovaná lahev") {
				newGoods.Sub = "lahev"
			}
			if strings.Contains(newGoods.Note, "plech") {
				newGoods.Sub = "plech"
			}

			// compare prices
			cleanForCompare := func(s string) string {
				s = strings.ReplaceAll(s, "\u00A0", "") // remove No-Break Space
				s = strings.ReplaceAll(s, "\u202F", "") // remove Narrow No-Break Space
				s = strings.ReplaceAll(s, " ", "")      // remove spaces
				s = strings.ToLower(s)
				return s
			}

			fullPrice := fmt.Sprintf("%s/%s", newGoods.Price, newGoods.Volume)
			if cleanForCompare(fullPrice) == cleanForCompare(newGoods.PricePerUnit) {
				newGoods.PricePerUnit = "\u00A0"
			}

			// append the struct to the global list
			if newGoods.Name != "" {
				goods = append(goods, newGoods)
			}
		})
	})

	return goods
}

// saveHtmlToCache - save HTML to cache
func saveHtmlToCache(cacheName string, content []byte) {
	if _, err := os.Stat(HTML_CACHE); os.IsNotExist(err) {
		err = os.MkdirAll(HTML_CACHE, 0755)
		if err != nil {
			log.Printf("[%s] 💥 error creating cache folder [%s]: %v", cacheName, HTML_CACHE, err)
			return
		}
	}
	filePath := filepath.Join(HTML_CACHE, cacheName)
	err := os.WriteFile(filePath, content, 0644)
	if err != nil {
		log.Printf("[%s] 💥 error saving to cache: %v", cacheName, err)
	}
}

// loadHtmlFromCache - load HTML from cache
func loadHtmlFromCache(cacheName string) (*goquery.Document, error) {
	filePath := filepath.Join(HTML_CACHE, cacheName)
	localFileContent, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(localFileContent)))
	if err != nil {
		log.Printf("[%s] 😵‍💫 error creating document from cache: %v", cacheName, err)
		return nil, err
	}
	return doc, nil
}

// saveImageToCache - save the original image to cache for processing
func saveImageToCache(imageUrl string) {
	if _, err := os.Stat(IMAGE_CACHE); os.IsNotExist(err) {
		err = os.MkdirAll(IMAGE_CACHE, 0755)
		if err != nil {
			log.Printf("[%s] 💥 error creating image cache folder: %v", IMAGE_CACHE, err)
			return
		}
	}

	fileName := filepath.Base(imageUrl)
	filePath := filepath.Join(IMAGE_CACHE, fileName)
	if _, err := os.Stat(filePath); err == nil {
		return
	}

	log.Printf("📥 downloading %s%s%s", ColorCyan, imageUrl, ColorReset)

	resp, err := http.Get(imageUrl)
	if err != nil {
		log.Printf("[%s] 💥 error downloading image: %v", imageUrl, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		log.Printf("[%s] 💥 failed to download image, code: %d", imageUrl, resp.StatusCode)
		return
	}
	file, err := os.Create(filePath)
	if err != nil {
		log.Printf("[%s] 💥 error creating file for image: %v", fileName, err)
		return
	}
	defer file.Close()
	_, err = io.Copy(file, resp.Body)
	if err != nil {
		log.Printf("[%s] 💥 error saving image to file: %v", fileName, err)
	}
}

// scrapePage - scrape page (cache/online)
func scrapePage(UA string, ctx context.Context, urlToScrape string, cacheName string, category string, query string, allGoods *[]Goods, mutex *sync.Mutex, wg *sync.WaitGroup) {
	defer wg.Done()

	// 1. try cache first
	doc, err := loadHtmlFromCache(cacheName)
	if err == nil {
		scrapedAt := time.Now().Format("20060102")
		if info, err := os.Stat(filepath.Join(HTML_CACHE, cacheName)); err == nil {
			scrapedAt = info.ModTime().Format("20060102")
		}
		goodsList := extractGoodsFromHtml(doc, category, query, scrapedAt)
		mutex.Lock()
		for _, good := range goodsList {
			saveImageToCache(good.ImageUrl)
		}
		*allGoods = append(*allGoods, goodsList...)
		mutex.Unlock()

		// console stats
		if len(goodsList) == 0 {
			log.Printf("🫥 %d %s %s0%s (cache) %s%s%s", len(*allGoods), query, ColorBlue, ColorReset, ColorCyan, urlToScrape, ColorReset)
		} else {
			log.Printf("📦 %d %s %s+%d%s", len(*allGoods), query, ColorBlue, len(goodsList), ColorReset)
		}
		return
	}

	// 2. Rate Limiter Acquisition (Only for network scrape)
	select {
	case <-ctx.Done():
		// Task cancelled before acquiring token
		return
	case <-rateLimiter:
		defer func() {
			// A. Calculate sleep time
			sleepTime := time.Duration(rand.Intn(SLEEP_RANDOM_MS)+SLEEP_STATIC_MS) * time.Millisecond

			// B. Wait on a Timer or Context Done (INTERRUPTIBLE SLEEP!)
			timer := time.NewTimer(sleepTime)

			select {
			case <-ctx.Done():
				timer.Stop()
				log.Printf("❌ [%s] sleep interrupted", query)
			case <-timer.C:
				// Timer finished normally.
			}

			// C. Return the token.
			rateLimiter <- struct{}{}
		}()
	}

	log.Printf("🔎 %s%s%s %s%s%s", ColorBold, query, ColorReset, ColorCyan, urlToScrape, ColorReset)

	client := &http.Client{
		Timeout: REQ_TIMEOUT,
	}
	req, err := http.NewRequestWithContext(ctx, "GET", urlToScrape, nil)
	if err != nil {
		log.Printf("[%s] 💥 error in request: %v", query, err)
		return
	}
	req.Header.Set("User-Agent", UA)
	res, err := client.Do(req)
	if err != nil {
		// log.Printf("[%s] 💥 error during request: %v", query, err)
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		log.Printf("[%s] 💥 request code [%d]: '%s'", query, res.StatusCode, res.Status)
		return
	}

	bodyBytes, err := io.ReadAll(res.Body)
	if err != nil {
		log.Printf("[%s] 💥 error reading response body: %v", query, err)
		return
	}
	resDoc, err := goquery.NewDocumentFromReader(bytes.NewReader(bodyBytes))
	if err != nil {
		log.Printf("[%s] 😵‍💫 error creating document: %v", query, err)
		return
	}

	// extract goods from HTML
	scrapedAt := time.Now().Format("20060102")
	goodsList := extractGoodsFromHtml(resDoc, category, query, scrapedAt)

	// save HTML to cache
	saveHtmlToCache(cacheName, bodyBytes)

	// extract goods images
	mutex.Lock()
	for _, good := range goodsList {
		saveImageToCache(good.ImageUrl)
	}
	*allGoods = append(*allGoods, goodsList...)
	total := len(*allGoods)
	mutex.Unlock()

	// console
	if total == 0 {
		log.Printf("🫥 %d %s %s0%s%s%s", total, query, ColorBlue, ColorCyan, urlToScrape, ColorReset)
		return
	} else {
		log.Printf("📦 %d %s %s+%d%s", total, query, ColorBlue, len(goodsList), ColorReset)
	}
}

// appendToCsv - append data to CSV file
func appendToCsv(goods []Goods, filename string, mutex *sync.Mutex) {
	mutex.Lock()
	defer mutex.Unlock()

	file, err := os.OpenFile(filename, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatalf("[%s] 💥 error opening for writing: %v", filename, err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	writer.Comma = ';'
	headers := []string{"Name", "Price", "PricePerUnit", "Discount", "Category", "Sub", "Note", "Club", "Volume", "Market", "Validity", "Url", "ImageUrl", "Query", "ScrapedAt"}
	writer.Write(headers)

	for _, item := range goods {
		item.ImageUrl = strings.TrimPrefix(item.ImageUrl, "https://img.kupi.cz/kupi/thumbs/")
		item.ImageUrl = strings.TrimPrefix(item.ImageUrl, "https://img.kupi.cz/img/no_img/no_discounts.png")

		cleanUrl := strings.TrimPrefix(item.Url, KOOPI_HOME_URL)
		writer.Write([]string{
			item.Name,
			item.Price,
			item.PricePerUnit,
			item.Discount,
			item.Category,
			item.Sub,
			item.Note,
			item.Club,
			item.Volume,
			item.Market,
			item.Validity,
			cleanUrl,
			item.ImageUrl,
			item.Query,
			item.ScrapedAt,
		})
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		log.Fatalf("[%s] 💥 error writing: %v", filename, err)
	}
}

// appendToJson - append data to JSON file
func appendToJson(goods []Goods, filename string, markets []string, mutex *sync.Mutex) {
	mutex.Lock()
	defer mutex.Unlock()

	// this map is used to find how many offers exist for a given product name/volume combination
	genericProductCounts := make(map[string]int)
	for _, item := range goods {
		genericHashKey := item.Name + item.Volume + item.Category + item.Sub
		genericProductCounts[genericHashKey]++
	}

	file, err := os.OpenFile(filename, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatalf("[%s] 💥 error opening for writing: %v", filename, err)
	}
	defer file.Close()

	var cleanedGoods []map[string]any
	for _, item := range goods {
		hashString := item.Name + item.Volume + item.Category + item.Sub // unique good hash (for ID)
		hash := md5.Sum([]byte(hashString))
		md5Hash := hex.EncodeToString(hash[:])

		// retrieve the offer count for the generic product
		genericHashKey := item.Name + item.Volume + item.Category + item.Sub
		offerCount := genericProductCounts[genericHashKey]

		cleanedItem := make(map[string]any)
		cleanedItem["id"] = md5Hash
		cleanedItem["cat"] = item.Category
		//cleanedItem["sub"] = item.Sub
		//cleanedItem["query"] = item.Query
		cleanedItem["name"] = item.Name
		cleanedItem["price"] = strings.Replace(item.Price, ",", ".", 1)
		cleanedItem["ppunit"] = strings.Replace(item.PricePerUnit, ".", ",", 1)
		cleanedItem["disc"] = item.Discount
		cleanedItem["note"] = item.Note
		cleanedItem["club"] = item.Club
		cleanedItem["vol"] = item.Volume
		cleanedItem["market"] = item.Market
		cleanedItem["valid"] = item.Validity
		cleanedItem["url"] = strings.TrimPrefix(item.Url, KOOPI_HOME_URL)
		//cleanedItem["scrapedat"] = item.ScrapedAt

		cleanPrice := strings.ReplaceAll(item.Price, "Kč", "")
		cleanPrice = strings.ReplaceAll(cleanPrice, " ", "")
		cleanPrice = strings.ReplaceAll(cleanPrice, "\u00a0", "")
		cleanPrice = strings.ReplaceAll(cleanPrice, "\u202F", "")
		cleanPrice = strings.Replace(cleanPrice, ",", ".", 1)
		cleanPrice = strings.TrimSpace(cleanPrice)

		// split price to parts: whole,decimal
		if priceFloat, err := strconv.ParseFloat(cleanPrice, 64); err == nil {
			whole, frac := math.Modf(priceFloat)
			cleanedItem["pw"] = strconv.Itoa(int(whole))
			cleanedItem["pd"] = fmt.Sprintf("%02d", int(math.Round(frac*100)))
		} else {
			cleanedItem["pw"] = cleanPrice
			cleanedItem["pd"] = "00"
		}

		// cat data.json | jq '.goods[].validity' | sort | uniq
		now := time.Now()
		scraped := item.ScrapedAt
		validity := item.Validity
		todayDateStr := now.Format("20060102")
		yesterdayDateStr := now.AddDate(0, 0, -1).Format("20060102")
		todayValidity := now.Format("končí DNES 2. 1.")
		tomorrowValidity := now.AddDate(0, 0, 1).Format("končí ZÍTRA 2. 1.")

		// validity transformations
		valcol := "green"
		isEndsToday := strings.Contains(validity, "dnes končí")
		isEndsTomorrow := strings.Contains(validity, "zítra končí")

		if isEndsToday || isEndsTomorrow {
			switch {
			case scraped == todayDateStr:
				if isEndsToday {
					validity = todayValidity
					valcol = "red"
				} else {
					validity = tomorrowValidity
					valcol = "orange"
				}
			case scraped == yesterdayDateStr:
				if isEndsToday {
					continue // včera končilo dnes -> vyřadit
				}
				validity = todayValidity
				valcol = "red"
			case scraped < yesterdayDateStr:
				continue // předevčírem a starší: jak "dnes končí", tak "zítra končí" už skončilo -> vyřadit
			}
		}

		// validity date in the past
		matchPast := rePastDate.FindStringSubmatch(item.Validity)
		if len(matchPast) >= 3 {
			dp, _ := strconv.Atoi(matchPast[1])
			mp, _ := strconv.Atoi(matchPast[2])
			endDate := time.Date(now.Year(), time.Month(mp), dp, 23, 59, 59, 0, time.Local)
			if endDate.After(now.AddDate(0, 6, 0)) {
				endDate = endDate.AddDate(-1, 0, 0)
			}
			if endDate.Before(now.AddDate(0, -6, 0)) {
				endDate = endDate.AddDate(1, 0, 0)
			}
			if now.After(endDate) {
				continue
			}
		}

		// validity date in the future
		match := reFutureDate.FindStringSubmatch(item.Validity)
		if len(match) >= 3 {
			d, _ := strconv.Atoi(match[1])
			m, _ := strconv.Atoi(match[2])
			startDate := time.Date(now.Year(), time.Month(m), d, 0, 0, 0, 0, time.Local)
			if startDate.Before(now.AddDate(0, 0, -1)) {
				startDate = startDate.AddDate(1, 0, 0)
			}
			if startDate.Sub(now).Hours() > 120 {
				valcol = "blue"
			}
		}

		// store the values
		cleanedItem["valcol"] = valcol
		cleanedItem["valid"] = validity

		// image
		imageURL := item.ImageUrl
		if before, ok := strings.CutSuffix(imageURL, ".png"); ok {
			imageURL = before + ".webp"
		} else if before0, ok0 := strings.CutSuffix(imageURL, ".jpg"); ok0 {
			imageURL = before0 + ".webp"
		}
		imageURL = strings.TrimPrefix(imageURL, "https://img.kupi.cz/kupi/thumbs/")
		imageURL = strings.TrimPrefix(imageURL, "https://img.kupi.cz/img/no_img/no_discounts.png")
		if imageURL == "" || strings.Contains(imageURL, "no_discounts") {
			imageURL = "default.webp"
		}
		cleanedItem["image"] = imageURL
		if offerCount <= 1 {
			cleanedItem["oc"] = ""
		} else {
			cleanedItem["oc"] = fmt.Sprintf("%d", offerCount)
		}

		cleanedItem["f"] = "0"
		nameLen := utf8.RuneCountInString(cleanedItem["name"].(string))
		switch {
		case nameLen > 45:
			cleanedItem["f"] = 2
		case nameLen > 25:
			cleanedItem["f"] = 1
		}

		cleanedGoods = append(cleanedGoods, cleanedItem)
	}

	// convert id hashes to integers, find unique keywords, create hashmap
	id := 1
	hashmap := make(map[string]int)
	wordsSeen := make(map[string]bool)
	keywordsIndex := make(map[string][]int)
	cleaner := strings.NewReplacer("%", "", "°", "", ",", " ", "!", "", "/", " ", "-", " ")
	var uniqueWords []string
	for i := range cleanedGoods {
		hash := cleanedGoods[i]["id"].(string)
		if _, exists := hashmap[hash]; !exists {
			hashmap[hash] = id
			id++
		}
		currentIntID := hashmap[hash]
		cleanedGoods[i]["id"] = currentIntID

		// processing unique keywords
		name := strings.ToLower(cleanedGoods[i]["name"].(string))
		for w := range strings.FieldsSeq(name) {
			w = removeDiacritics(w)
			w = cleaner.Replace(w)
			w = strings.Trim(w, ".,;:!/-+‑")
			w = nonAlphanumeric.ReplaceAllString(w, "")
			if len(w) >= 3 && len(w) <= 20 && strings.Trim(w, "0123456789") != "" {
				existingIDs := keywordsIndex[w]
				if len(existingIDs) == 0 || existingIDs[len(existingIDs)-1] != currentIntID {
					keywordsIndex[w] = append(existingIDs, currentIntID)
				}
				if !wordsSeen[w] {
					wordsSeen[w] = true
					uniqueWords = append(uniqueWords, w)
				}
			}
		}
	}
	sort.Strings(uniqueWords)

	// reverse hashmap for quick JavaScript pairing
	reversedHashmap := make(map[int]string)
	for hash, index := range hashmap {
		reversedHashmap[index] = hash
	}

	// count items
	catCounts := make(map[string]int)
	for _, item := range cleanedGoods {
		catCounts[item["cat"].(string)]++
	}

	// JSON output data
	outputData := make(map[string]any)
	outputData["catcounts"] = catCounts
	outputData["count"] = len(cleanedGoods)
	outputData["created"] = time.Now().Format(time.RFC3339)
	outputData["goods"] = cleanedGoods
	outputData["idhashmap"] = reversedHashmap
	outputData["keywords"] = strings.Join(uniqueWords, " ")
	outputData["keywordsindex"] = keywordsIndex
	outputData["markets"] = markets

	// save to JSON
	encoder := json.NewEncoder(file)

	// pretty print vs compact
	//encoder.SetIndent("", "  ")

	if err := encoder.Encode(outputData); err != nil {
		log.Fatalf("[%s] 💥 error writing to JSON: %v", filename, err)
	}
}

func main() {
	if !checkLock() {
		os.Exit(1)
	}
	defer unlockLock()

	// set flags
	log.SetFlags(0)

	// set random UA
	UA := UserAgents[rand.Intn(len(UserAgents))]
	log.Printf("UA: %s", UA)

	// set rate limiter
	rateLimiter = make(chan struct{}, MAX_THREADS)
	for range MAX_THREADS {
		rateLimiter <- struct{}{}
	}

	// just to be sure make blocked goods lowercase
	for i, v := range blockedGoods {
		blockedGoods[i] = strings.ToLower(v)
	}

	// load input CSV
	file, err := os.Open(INPUT_CSV)
	if err != nil {
		log.Fatalf("[%s] 💥 error opening: %v", INPUT_CSV, err)
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.Comma = ','
	reader.FieldsPerRecord = -1
	inputRecords, err := reader.ReadAll()
	if err != nil {
		log.Fatalf("[%s] 💥 error reading: %v", INPUT_CSV, err)
	}

	if len(inputRecords) == 0 {
		log.Printf("😐️ [%s] is empty. Nothing to scrape.", INPUT_CSV)
		return
	}

	var urlsToScrape []struct {
		url      string
		cacheKey string
		category string
		query    string
	}

	// generate URLs to scrape
	for _, record := range inputRecords {
		if len(record) < 2 || strings.TrimSpace(record[0]) == "" || strings.TrimSpace(record[1]) == "" {
			continue
		}
		category := strings.TrimSpace(record[0])
		query := strings.TrimSpace(record[1])
		pages, _ := strconv.Atoi(strings.TrimSpace(record[2]))
		escapedQuery := url.QueryEscape(query)

		for pageNum := 1; pageNum <= pages; pageNum++ {
			var urlStr string
			if pageNum == 1 {
				urlStr = KOOPI_SEARCH_URL + escapedQuery
			} else {
				urlStr = fmt.Sprintf("%s%s%s%d", KOOPI_SEARCH_URL, escapedQuery, KOOPI_SUBPAGE, pageNum)
			}
			cacheKey := fmt.Sprintf("%s-%d.html", strings.ReplaceAll(query, " ", "-"), pageNum)
			urlsToScrape = append(urlsToScrape, struct {
				url      string
				cacheKey string
				category string
				query    string
			}{urlStr, cacheKey, category, query})
		}
	}

	urlsToScrape2 := make([]struct {
		url      string
		cacheKey string
		category string
		query    string
	}, len(urlsToScrape))

	// unshuffled original copy of the list
	copy(urlsToScrape2, urlsToScrape)

	// shuffle URLs
	rand.Shuffle(len(urlsToScrape), func(i, j int) {
		urlsToScrape[i], urlsToScrape[j] = urlsToScrape[j], urlsToScrape[i]
	})

	// check limits
	if len(urlsToScrape) == 0 {
		log.Println("🍀 Nothing to scrape.")
		return
	}

	// check limits
	if len(urlsToScrape) > MAX_SCRAPED_GOODS {
		log.Println("😶 Applying MAX_SCRAPED_GOODS limit.")
		urlsToScrape = urlsToScrape[:MAX_SCRAPED_GOODS]
	}

	var newScrapedGoods []Goods
	var csvMutex sync.Mutex
	var goodsMutex sync.Mutex
	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// signals handling
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-signals
		log.Println("\n\n🤯 Ctrl+C ...")
		cancel()
	}()

	// concurrency
	concurrencyLimit := make(chan struct{}, MAX_THREADS)

	// workers
	for _, urlData := range urlsToScrape {
		wg.Add(1)
		concurrencyLimit <- struct{}{}
		go func(urlData struct {
			url      string
			cacheKey string
			category string
			query    string
		}) {
			defer func() {
				<-concurrencyLimit
			}()
			scrapePage(UA, ctx, urlData.url, urlData.cacheKey, urlData.category, urlData.query, &newScrapedGoods, &goodsMutex, &wg)
		}(urlData)
	}

	// wait for workers to finish
	wg.Wait()

	// deduplication
	finalGoods := deduplicateGoods(newScrapedGoods)

	// create stats
	uniqueMarkets := make(map[string]struct{})
	marketCounts := make(map[string]int)
	uniqueVolumes := make(map[string]struct{})

	// process deterministic category
	for i := range finalGoods {
		for _, mapping := range urlsToScrape2 {
			if mapping.query == "" {
				continue
			}
			if strings.Contains(strings.ToLower(finalGoods[i].Name), strings.ToLower(mapping.query)) {
				finalGoods[i].Category = mapping.category
				break
			}
		}
	}

	// unique markets and volumes
	for _, good := range finalGoods {
		if good.Market != "" {
			uniqueMarkets[good.Market] = struct{}{}
			marketCounts[good.Market]++
		}
		if good.Volume != "" {
			uniqueVolumes[good.Volume] = struct{}{}
		}
	}

	// Markets stats
	var marketsList []string
	for market := range uniqueMarkets {
		marketsList = append(marketsList, market)
	}
	sort.Strings(marketsList)
	var marketStatsList []string
	for _, market := range marketsList {
		marketStatsList = append(marketStatsList, fmt.Sprintf("%s (%d)", market, marketCounts[market]))
	}
	fmt.Printf("\n🏪 Markets by name [%d]: %s\n", len(marketStatsList), strings.Join(marketStatsList, ", "))

	// Markets stats (podle počtu slev sestupně)
	sort.Slice(marketsList, func(i, j int) bool {
		if marketCounts[marketsList[i]] == marketCounts[marketsList[j]] {
			return marketsList[i] < marketsList[j]
		}
		return marketCounts[marketsList[i]] > marketCounts[marketsList[j]]
	})
	var marketStatsSortedList []string
	for _, market := range marketsList {
		marketStatsSortedList = append(marketStatsSortedList, fmt.Sprintf("%s (%d)", market, marketCounts[market]))
	}
	fmt.Printf("\n\n🏆 Markets by count [%d]: %s\n", len(marketStatsSortedList), strings.Join(marketStatsSortedList, ", "))

	// Volumes stats
	var volumesList []string
	for volume := range uniqueVolumes {
		volumesList = append(volumesList, volume)
	}
	sort.Strings(volumesList)
	//fmt.Printf("\n🥡 Volumes [%d]: %s\n", len(volumesList), strings.Join(volumesList, ", "))

	// save to CSV
	c := collate.New(language.Czech)
	sort.Slice(finalGoods, func(i, j int) bool {
		return c.CompareString(finalGoods[i].Name, finalGoods[j].Name) < 0
	})
	appendToCsv(finalGoods, OUTPUT_CSV, &csvMutex)

	// save to JSON
	cExport := collate.New(language.Czech, collate.IgnoreCase)
	sort.Slice(marketsList, func(i, j int) bool {
		return cExport.CompareString(marketsList[i], marketsList[j]) < 0
	})
	appendToJson(finalGoods, OUTPUT_JSON, marketsList, &csvMutex)

	fmt.Printf("\n🍀 Scraper finished with %d unique items.\n\n", len(finalGoods))

	// compute frequences
	wordFreq := make(map[string]int)
	for _, item := range finalGoods {
		bone := getBone(item.Name)
		for w := range strings.FieldsSeq(bone) {
			wordFreq[w]++
		}
	}
	for _, item := range finalGoods {
		words := strings.Fields(getBone(item.Name))
		if len(words) == 0 {
			continue
		}
		totalScore := 0
		for _, w := range words {
			totalScore += wordFreq[w]
		}
		avgFreq := totalScore / len(words)
		if avgFreq < 2 {
			fmt.Printf("👻 %-40s\n", item.Name)
		}
	}

	fmt.Println()
}
