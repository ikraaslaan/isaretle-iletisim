package services

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"isaretle-iletisim/backend/internal/models"
)

// AIService yerel Ollama vizyon modeli ile fotoğraf doğrulama işlemlerini yürütür
type AIService struct {
	baseURL    string
	modelName  string
	httpClient *http.Client
}

// NewAIService yeni bir AIService örneği oluşturur
func NewAIService(baseURL, modelName string) *AIService {
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	if modelName == "" {
		modelName = "gemma4:12b"
	}

	return &AIService{
		baseURL:   baseURL,
		modelName: modelName,
		httpClient: &http.Client{
			Timeout: 120 * time.Second, // Yerel model ilk yüklemede zaman alabilir
		},
	}
}

type ollamaGenerateRequest struct {
	Model   string                 `json:"model"`
	Prompt  string                 `json:"prompt"`
	Images  []string               `json:"images"`
	Format  string                 `json:"format"`
	Stream  bool                   `json:"stream"`
	Think   *bool                  `json:"think"`
	Options map[string]interface{} `json:"options,omitempty"`
}

type ollamaGenerateResponse struct {
	Response string `json:"response"`
	Done     bool   `json:"done"`
	Error    string `json:"error,omitempty"`
}

// ValidateSignPhoto fotoğrafı yerel Ollama modeline göndererek işaret dili doğrulamasını yapar
func (s *AIService) ValidateSignPhoto(ctx context.Context, signLabel string, imageBytes []byte) (*models.AIValidationResult, error) {
	if len(imageBytes) == 0 {
		return nil, errors.New("incelenecek fotoğraf verisi boş")
	}

	label := strings.TrimSpace(signLabel)
	if label == "" {
		label = "Belirtilmemiş"
	}

	base64Img := base64.StdEncoding.EncodeToString(imageBytes)

	prompt := fmt.Sprintf(`Sen görsel kalite, el tespiti ve jest analizi odaklı bir ön denetçisisin.

Bu görsel, kullanıcının işaret dili yaparken el bölgesinden kırpılmış odak karesidir.
Görseli spesifik bir kelime anlamından BAĞIMSIZ olarak, yalnızca el yapısı ve teknik kalite açısından incele:

1. Görselde belirgin ve net bir insan eli/parmak yapısı var mı?
2. Bu el ve parmak duruşu genel olarak bir işaret dili jesti/harfi olmaya uygun mu (yoksa fincan tutma, öylesine durma, rastgele hareket gibi geçersiz bir duruş mu)?
3. Kadrajda aşırı bulanıklık, düşük ışık veya elin kadraj dışına taşması gibi teknik bir kusur var mı?

YALNIZCA şu JSON şemasında yanıt ver:
{
  "is_hand_detected": <true veya false>,
  "is_plausible_sign": <true veya false (bir işaret dili jesti olma potansiyeli var mı)>,
  "quality_score": <0 ile 100 arasında teknik kalite puanı>,
  "is_usable": <true veya false (veri setine ve hakem onayına girmeye uygun mu)>,
  "reasoning": "<Türkçe 1-2 cümlelik kısa değerlendirme>",
  "issues": "<Varsa kusurlar: bulanık, karanlık, el kesilmiş, işaret dili duruşu değil vb. (yoksa 'yok')>"
}`)

	thinkVal := false
	reqBody := ollamaGenerateRequest{
		Model:   s.modelName,
		Prompt:  prompt,
		Images:  []string{base64Img},
		Format:  "json",
		Stream:  false,
		Think:   &thinkVal,
		Options: map[string]interface{}{
			"temperature": 0.1,
		},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("istek gövdesi serileştirilemedi: %w", err)
	}

	url := fmt.Sprintf("%s/api/generate", strings.TrimRight(s.baseURL, "/"))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("HTTP isteği oluşturulamadı: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("yerel Ollama servisine erişilemedi (http://localhost:11434): %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Ollama servisi hata kodu döndürdü: %d", resp.StatusCode)
	}

	var ollamaResp ollamaGenerateResponse
	if err := json.NewDecoder(resp.Body).Decode(&ollamaResp); err != nil {
		return nil, fmt.Errorf("Ollama yanıtı okunamadı: %w", err)
	}

	if ollamaResp.Error != "" {
		return nil, fmt.Errorf("Ollama hatası: %s", ollamaResp.Error)
	}

	// Model yanıtındaki JSON'ı temizle ve ayrıştır
	log.Printf("🤖 Ollama Ham Yanıt: %s\n", ollamaResp.Response)
	cleanJSON := cleanJSONText(ollamaResp.Response)

	type ollamaModelOutput struct {
		IsHandDetected  bool   `json:"is_hand_detected"`
		IsPlausibleSign bool   `json:"is_plausible_sign"`
		QualityScore    int    `json:"quality_score"`
		IsUsable        bool   `json:"is_usable"`
		Reasoning       string `json:"reasoning"`
		Issues          string `json:"issues"`
	}

	var parsed ollamaModelOutput
	if err := json.Unmarshal([]byte(cleanJSON), &parsed); err != nil {
		// Model JSON biçiminde hata yaptıysa güvenli bir varsayılan oluştur
		return &models.AIValidationResult{
			Passed:          false,
			Confidence:      50,
			QualityScore:    50,
			IsHandDetected:  false,
			IsPlausibleSign: false,
			IsUsable:        false,
			Reasoning:       "Model görseli analiz etti ancak yanıt standart formatta ayrıştırılamadı.",
			Details:         ollamaResp.Response,
			ModelUsed:       s.modelName,
		}, nil
	}

	// Sınır kontrolleri
	if parsed.QualityScore < 0 {
		parsed.QualityScore = 0
	} else if parsed.QualityScore > 100 {
		parsed.QualityScore = 100
	}

	// %70 ve üzeri teknik kalite puanı yeterli kabul edilir
	passed := parsed.QualityScore >= 70

	details := ""
	if strings.TrimSpace(parsed.Issues) != "" && strings.ToLower(strings.TrimSpace(parsed.Issues)) != "yok" {
		details = fmt.Sprintf("Kusurlar: %s", parsed.Issues)
	}

	result := models.AIValidationResult{
		Passed:          passed,
		Confidence:      parsed.QualityScore,
		QualityScore:    parsed.QualityScore,
		IsHandDetected:  parsed.IsHandDetected,
		IsPlausibleSign: parsed.IsPlausibleSign,
		IsUsable:        parsed.IsUsable,
		Reasoning:       parsed.Reasoning,
		Issues:          parsed.Issues,
		Details:         details,
		ModelUsed:       s.modelName,
	}

	return &result, nil
}

func cleanJSONText(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "```json") {
		trimmed = strings.TrimPrefix(trimmed, "```json")
	} else if strings.HasPrefix(trimmed, "```") {
		trimmed = strings.TrimPrefix(trimmed, "```")
	}
	trimmed = strings.TrimSuffix(trimmed, "```")
	return strings.TrimSpace(trimmed)
}
