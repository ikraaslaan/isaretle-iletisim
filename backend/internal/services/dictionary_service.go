package services

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode"
)

type dictEntry struct {
	Word         string
	Upper        string
	Norm         string
	FirstLetter  string
	IsSingleWord bool
}

// DictionarySearchResponse sözlük arama yanıtını temsil eder
type DictionarySearchResponse struct {
	Items []string `json:"items"`
	Total int      `json:"total"`
}

// DictionaryService temiz_sozluk.json verisini bellekte tutar ve hızlı arama/doğrulama sağlar
type DictionaryService struct {
	entries  []dictEntry
	validSet map[string]string // büyük harf / normalize -> orijinal kelime
}

var trReplacer = strings.NewReplacer(
	"ç", "c", "Ç", "c",
	"ğ", "g", "Ğ", "g",
	"ı", "i", "I", "i", "İ", "i",
	"ö", "o", "Ö", "o",
	"ş", "s", "Ş", "s",
	"ü", "u", "Ü", "u",
	"â", "a", "Â", "a",
	"î", "i", "Î", "i",
	"û", "u", "Û", "u",
)

func normalizeSearchText(s string) string {
	replaced := trReplacer.Replace(strings.TrimSpace(s))
	return strings.ToLower(replaced)
}

func toTurkishUpper(s string) string {
	return strings.ToUpperSpecial(unicode.TurkishCase, strings.TrimSpace(s))
}

func extractFirstLetter(word string) string {
	trimmed := strings.TrimSpace(word)
	if trimmed == "" {
		return "#"
	}
	for _, r := range trimmed {
		if unicode.IsLetter(r) {
			up := toTurkishUpper(string(r))
			// ASCII eşdeğeri harf grubu
			switch up {
			case "Ç":
				return "C"
			case "Ğ":
				return "G"
			case "İ", "I":
				return "I"
			case "Ö":
				return "O"
			case "Ş":
				return "S"
			case "Ü":
				return "U"
			case "Â":
				return "A"
			case "Î":
				return "I"
			case "Û":
				return "U"
			default:
				return up
			}
		}
		return "#"
	}
	return "#"
}

// NewDictionaryService JSON sözlük dosyasını yükler ve indeksler
func NewDictionaryService(filePath string) (*DictionaryService, error) {
	paths := []string{filePath, "./data/temiz_sozluk.json", "../backend/data/temiz_sozluk.json"}
	var rawBytes []byte
	var err error
	for _, p := range paths {
		if p == "" {
			continue
		}
		rawBytes, err = os.ReadFile(p)
		if err == nil {
			break
		}
	}
	if err != nil {
		return nil, fmt.Errorf("sözlük dosyası okunamadı: %w", err)
	}

	var words []string
	if err := json.Unmarshal(rawBytes, &words); err != nil {
		return nil, fmt.Errorf("sözlük JSON ayrıştırılamadı: %w", err)
	}

	entries := make([]dictEntry, 0, len(words))
	validSet := make(map[string]string, len(words)*2)

	for _, w := range words {
		trimmed := strings.TrimSpace(w)
		if trimmed == "" {
			continue
		}
		upper := toTurkishUpper(trimmed)
		norm := normalizeSearchText(trimmed)
		firstLetter := extractFirstLetter(trimmed)
		isSingle := firstLetter != "#" && !strings.ContainsAny(trimmed, " ().,-'")

		entries = append(entries, dictEntry{
			Word:         trimmed,
			Upper:        upper,
			Norm:         norm,
			FirstLetter:  firstLetter,
			IsSingleWord: isSingle,
		})

		validSet[trimmed] = trimmed
		validSet[upper] = trimmed
		validSet[strings.ToUpper(trimmed)] = trimmed
	}

	return &DictionaryService{
		entries:  entries,
		validSet: validSet,
	}, nil
}

// ValidateLabel seçilen etiketin sözlükte var olup olmadığını kontrol eder
func (s *DictionaryService) ValidateLabel(label string) (string, bool) {
	trimmed := strings.TrimSpace(label)
	if trimmed == "" {
		return "", false
	}
	if s == nil || len(s.validSet) == 0 {
		return toTurkishUpper(trimmed), true
	}
	if canonical, ok := s.validSet[trimmed]; ok {
		return toTurkishUpper(canonical), true
	}
	up := toTurkishUpper(trimmed)
	if canonical, ok := s.validSet[up]; ok {
		return toTurkishUpper(canonical), true
	}
	if canonical, ok := s.validSet[strings.ToUpper(trimmed)]; ok {
		return toTurkishUpper(canonical), true
	}
	return "", false
}

// Search sözlük içinde arama ve harf filtrelemesi yapar
func (s *DictionaryService) Search(query string, letter string, limit int) DictionarySearchResponse {
	if limit <= 0 {
		limit = 80
	}
	if limit > 250 {
		limit = 250
	}

	normQuery := normalizeSearchText(query)
	normLetter := strings.ToUpper(strings.TrimSpace(letter))
	if normLetter == "TÜMÜ" || normLetter == "ALL" {
		normLetter = ""
	}

	// Arama terimi yoksa: seçilen harfe (veya tümüne) göre tek kelimeleri önceliklendirerek listele
	if normQuery == "" {
		var singleWords []string
		var phrases []string
		total := 0

		for _, e := range s.entries {
			if normLetter != "" {
				if e.FirstLetter != normLetter {
					continue
				}
			} else if e.FirstLetter == "#" {
				// Varsayılan görünümde noktalama ile başlayan deyimleri en sona bırak
				continue
			}

			total++
			if e.IsSingleWord {
				if len(singleWords) < limit {
					singleWords = append(singleWords, e.Word)
				}
			} else if len(singleWords)+len(phrases) < limit {
				phrases = append(phrases, e.Word)
			}
		}

		result := append(singleWords, phrases...)
		if len(result) > limit {
			result = result[:limit]
		}
		if result == nil {
			result = []string{}
		}
		return DictionarySearchResponse{
			Items: result,
			Total: total,
		}
	}

	// Arama terimi varsa: 4 kademeli akıllı sıralama
	// 1: Tam eşleşme, 2: Tek kelime başlangıç, 3: İfade başlangıç, 4: İçeren
	var exactMatches []string
	var singlePrefix []string
	var phrasePrefix []string
	var containsMatches []string
	total := 0

	for _, e := range s.entries {
		if normLetter != "" && e.FirstLetter != normLetter {
			continue
		}

		if e.Norm == normQuery {
			total++
			exactMatches = append(exactMatches, e.Word)
		} else if strings.HasPrefix(e.Norm, normQuery) {
			total++
			if e.IsSingleWord {
				if len(singlePrefix) < limit {
					singlePrefix = append(singlePrefix, e.Word)
				}
			} else {
				if len(phrasePrefix) < limit {
					phrasePrefix = append(phrasePrefix, e.Word)
				}
			}
		} else if strings.Contains(e.Norm, normQuery) {
			total++
			if len(containsMatches) < limit {
				containsMatches = append(containsMatches, e.Word)
			}
		}
	}

	result := make([]string, 0, limit)
	for _, list := range [][]string{exactMatches, singlePrefix, phrasePrefix, containsMatches} {
		for _, item := range list {
			if len(result) >= limit {
				break
			}
			result = append(result, item)
		}
		if len(result) >= limit {
			break
		}
	}

	return DictionarySearchResponse{
		Items: result,
		Total: total,
	}
}
