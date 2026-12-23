package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/pkg/crypto"

	"github.com/Notifuse/notifuse/internal/domain/mocks"
	pkgmocks "github.com/Notifuse/notifuse/pkg/mocks"

	"github.com/golang/mock/gomock"

	"github.com/stretchr/testify/assert"

	"github.com/stretchr/testify/require"
)

// setupEmailHandlerTest prepares a test environment for email handler tests
func setupEmailHandlerTest(t *testing.T) (*mocks.MockEmailServiceInterface, *pkgmocks.MockLogger, *EmailHandler, []byte) {
	ctrl := gomock.NewController(t)
	t.Cleanup(func() { ctrl.Finish() })

	mockService := mocks.NewMockEmailServiceInterface(ctrl)
	mockLogger := pkgmocks.NewMockLogger(ctrl)

	// Setup common logger expectations
	mockLogger.EXPECT().WithField(gomock.Any(), gomock.Any()).Return(mockLogger).AnyTimes()
	mockLogger.EXPECT().WithFields(gomock.Any()).Return(mockLogger).AnyTimes()
	mockLogger.EXPECT().Info(gomock.Any()).AnyTimes()
	mockLogger.EXPECT().Debug(gomock.Any()).AnyTimes()
	mockLogger.EXPECT().Warn(gomock.Any()).AnyTimes()
	mockLogger.EXPECT().Error(gomock.Any()).AnyTimes()
	mockLogger.EXPECT().Fatal(gomock.Any()).AnyTimes()

	// Create key pair for testing
	jwtSecret := []byte("test-jwt-secret-key-for-testing-32bytes")
	handler := NewEmailHandler(mockService, func() ([]byte, error) { return jwtSecret, nil }, mockLogger, "test-secret-key")

	return mockService, mockLogger, handler, []byte("test-secret-key")
}

func TestNewEmailHandler(t *testing.T) {
	// Arrange
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockService := mocks.NewMockEmailServiceInterface(ctrl)
	mockLogger := pkgmocks.NewMockLogger(ctrl)
	jwtSecret := []byte("test-jwt-secret-key-for-testing-32bytes")
	// Act
	handler := NewEmailHandler(mockService, func() ([]byte, error) { return jwtSecret, nil }, mockLogger, "test-secret-key")

	// Assert
	assert.NotNil(t, handler)
	assert.Equal(t, mockService, handler.emailService)
	assert.NotNil(t, handler.getJWTSecret)
	assert.Equal(t, mockLogger, handler.logger)
	assert.Equal(t, "test-secret-key", handler.secretKey)
}

func TestEmailHandler_RegisterRoutes(t *testing.T) {
	// Arrange
	_, _, handler, _ := setupEmailHandlerTest(t)

	// Create a multiplexer to register routes with
	mux := http.NewServeMux()

	// Register routes with the mux
	handler.RegisterRoutes(mux)

	// Create a test server with the mux
	server := httptest.NewServer(mux)
	defer server.Close()

	// Create an authenticated request to verify the route exists
	reqBody := bytes.NewReader([]byte("{}"))
	req, err := http.NewRequest(http.MethodPost, server.URL+"/api/email.testProvider", reqBody)
	require.NoError(t, err)

	// Set content type
	req.Header.Set("Content-Type", "application/json")

	// Act
	client := &http.Client{}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	// Assert
	// We expect a 401 Unauthorized since we didn't provide authentication
	// The important part is that the route exists and returns a response
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestEmailHandler_HandleTestEmailProvider(t *testing.T) {
	tests := []struct {
		name           string
		method         string
		reqBody        interface{}
		setupMock      func(*mocks.MockEmailServiceInterface)
		expectedStatus int
		expectedResp   *domain.TestEmailProviderResponse
	}{
		{
			name:           "Method not allowed",
			method:         http.MethodGet,
			reqBody:        nil,
			setupMock:      func(m *mocks.MockEmailServiceInterface) {},
			expectedStatus: http.StatusMethodNotAllowed,
			expectedResp:   nil,
		},
		{
			name:           "Invalid request body",
			method:         http.MethodPost,
			reqBody:        "invalid json",
			setupMock:      func(m *mocks.MockEmailServiceInterface) {},
			expectedStatus: http.StatusBadRequest,
			expectedResp:   nil,
		},
		{
			name:   "Missing recipient email",
			method: http.MethodPost,
			reqBody: domain.TestEmailProviderRequest{
				WorkspaceID: "workspace123",
				Provider: domain.EmailProvider{
					Kind: domain.EmailProviderKindSMTP,
				},
				// Missing To field
			},
			setupMock:      func(m *mocks.MockEmailServiceInterface) {},
			expectedStatus: http.StatusBadRequest,
			expectedResp:   nil,
		},
		{
			name:   "Missing workspace ID",
			method: http.MethodPost,
			reqBody: domain.TestEmailProviderRequest{
				To: "test@example.com",
				Provider: domain.EmailProvider{
					Kind: domain.EmailProviderKindSMTP,
				},
				// Missing WorkspaceID field
			},
			setupMock:      func(m *mocks.MockEmailServiceInterface) {},
			expectedStatus: http.StatusBadRequest,
			expectedResp:   nil,
		},
		{
			name:   "Service error",
			method: http.MethodPost,
			reqBody: domain.TestEmailProviderRequest{
				WorkspaceID: "workspace123",
				To:          "test@example.com",
				Provider: domain.EmailProvider{
					Kind: domain.EmailProviderKindSMTP,
					Senders: []domain.EmailSender{
						domain.NewEmailSender("sender@example.com", "Test Sender"),
					},
					SMTP: &domain.SMTPSettings{
						Host:     "smtp.example.com",
						Port:     587,
						Username: "user@example.com",
					},
				},
			},
			setupMock: func(m *mocks.MockEmailServiceInterface) {
				m.EXPECT().
					TestEmailProvider(gomock.Any(), "workspace123", gomock.Any(), gomock.Any(),
						"test@example.com",
					).
					Return(errors.New("service error"))
			},
			expectedStatus: http.StatusOK,
			expectedResp: &domain.TestEmailProviderResponse{
				Success: false,
				Error:   "service error",
			},
		},
		{
			name:   "Success",
			method: http.MethodPost,
			reqBody: domain.TestEmailProviderRequest{
				WorkspaceID: "workspace123",
				To:          "test@example.com",
				Provider: domain.EmailProvider{
					Kind: domain.EmailProviderKindSMTP,
					Senders: []domain.EmailSender{
						domain.NewEmailSender("sender@example.com", "Test Sender"),
					},
					SMTP: &domain.SMTPSettings{
						Host:     "smtp.example.com",
						Port:     587,
						Username: "user@example.com",
					},
				},
			},
			setupMock: func(m *mocks.MockEmailServiceInterface) {
				m.EXPECT().
					TestEmailProvider(gomock.Any(), "workspace123", gomock.Any(), gomock.Any(),
						"test@example.com",
					).
					Return(nil)
			},
			expectedStatus: http.StatusOK,
			expectedResp: &domain.TestEmailProviderResponse{
				Success: true,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			mockService, _, handler, _ := setupEmailHandlerTest(t)
			tc.setupMock(mockService)

			// Create request
			var reqBody []byte
			var err error

			if tc.reqBody != nil {
				if strBody, ok := tc.reqBody.(string); ok {
					reqBody = []byte(strBody)
				} else {
					reqBody, err = json.Marshal(tc.reqBody)
					require.NoError(t, err)
				}
			}

			req := httptest.NewRequest(tc.method, "/api/email.testProvider", bytes.NewReader(reqBody))
			req.Header.Set("Content-Type", "application/json")

			// Create a response recorder
			w := httptest.NewRecorder()

			// Act - call the handler directly instead of through the mux
			handler.handleTestEmailProvider(w, req)

			// Assert
			assert.Equal(t, tc.expectedStatus, w.Code)

			if tc.expectedResp != nil {
				var response domain.TestEmailProviderResponse
				err = json.NewDecoder(w.Body).Decode(&response)
				require.NoError(t, err)
				assert.Equal(t, tc.expectedResp.Success, response.Success)
				if tc.expectedResp.Error != "" {
					assert.Equal(t, tc.expectedResp.Error, response.Error)
				}
			}
		})
	}
}

func TestEmailHandler_HandleClickRedirection(t *testing.T) {
	tests := []struct {
		name               string
		queryParams        map[string]string
		setupExpectations  func(*mocks.MockEmailServiceInterface)
		expectedStatusCode int
		expectedRedirectTo string
		expectedBody       string
	}{
		{
			name: "Success with all parameters",
			queryParams: map[string]string{
				"mid": "message-123",
				"wid": "workspace-123",
				"url": "https://example.com",
				"ts":  strconv.FormatInt(time.Now().Add(-10*time.Second).Unix(), 10), // 10 seconds ago
			},
			setupExpectations: func(mockEmailService *mocks.MockEmailServiceInterface) {
				// Legacy /visit URLs are forgeable query params: aggregate-only
				mockEmailService.EXPECT().
					VisitLink(gomock.Any(), "message-123", "workspace-123", "", gomock.Any()).
					Return(nil)
			},
			expectedStatusCode: http.StatusOK,
			expectedRedirectTo: "https://example.com",
		},
		{
			name: "Missing message ID or workspace ID",
			queryParams: map[string]string{
				"url": "https://example.com",
			},
			setupExpectations:  func(*mocks.MockEmailServiceInterface) {},
			expectedStatusCode: http.StatusOK,
			expectedRedirectTo: "https://example.com",
		},
		{
			name:               "Missing URL parameter",
			queryParams:        map[string]string{},
			setupExpectations:  func(*mocks.MockEmailServiceInterface) {},
			expectedStatusCode: http.StatusBadRequest,
			expectedBody:       "Missing redirect URL\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Setup - create fresh mocks for each test case
			mockEmailService, _, handler, _ := setupEmailHandlerTest(t)

			// Setup request
			req := httptest.NewRequest(http.MethodGet, "/visit", nil)
			q := req.URL.Query()
			for key, value := range tt.queryParams {
				q.Add(key, value)
			}
			req.URL.RawQuery = q.Encode()
			// Set a normal browser user-agent to pass bot detection
			req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0.0.0")

			// Setup expectations
			tt.setupExpectations(mockEmailService)

			// Create response recorder
			w := httptest.NewRecorder()

			// Call the handler
			handler.handleClickRedirection(w, req.WithContext(context.Background()))

			// Assertions
			assert.Equal(t, tt.expectedStatusCode, w.Code)

			if tt.expectedRedirectTo != "" {
				location := w.Header().Get("Location")
				assert.Empty(t, location)
				assert.Contains(t, w.Body.String(), tt.expectedRedirectTo)
			}

			if tt.expectedBody != "" {
				assert.Equal(t, tt.expectedBody, w.Body.String())
			}
		})
	}
}

func TestEmailHandler_HandleEncryptedClick(t *testing.T) {
	oldTimestamp := strconv.FormatInt(time.Now().Add(-10*time.Second).Unix(), 10)
	freshTimestamp := strconv.FormatInt(time.Now().Unix(), 10)

	tests := []struct {
		name               string
		tokenPayload       string
		userAgent          string
		setupExpectations  func(*mocks.MockEmailServiceInterface)
		expectedStatusCode int
		expectedRedirectTo string
	}{
		{
			name:         "records click with decrypted destination URL",
			tokenPayload: "message-123\nworkspace-123\n" + oldTimestamp + "\nhttps://shop.example.org/product",
			userAgent:    "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0.0.0",
			setupExpectations: func(mockEmailService *mocks.MockEmailServiceInterface) {
				mockEmailService.EXPECT().
					VisitLink(gomock.Any(), "message-123", "workspace-123", "https://shop.example.org/product", gomock.Any()).
					Return(nil)
			},
			expectedStatusCode: http.StatusOK,
			expectedRedirectTo: "https://shop.example.org/product",
		},
		{
			name:               "bot user agent records nothing but still redirects",
			tokenPayload:       "message-123\nworkspace-123\n" + oldTimestamp + "\nhttps://example.com/product",
			userAgent:          "Googlebot/2.1 (+http://www.google.com/bot.html)",
			setupExpectations:  func(*mocks.MockEmailServiceInterface) {},
			expectedStatusCode: http.StatusOK,
			expectedRedirectTo: "https://example.com/product",
		},
		{
			name:               "too-fast click records nothing but still redirects",
			tokenPayload:       "message-123\nworkspace-123\n" + freshTimestamp + "\nhttps://example.com/product",
			userAgent:          "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0.0.0",
			setupExpectations:  func(*mocks.MockEmailServiceInterface) {},
			expectedStatusCode: http.StatusOK,
			expectedRedirectTo: "https://example.com/product",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockEmailService, _, handler, _ := setupEmailHandlerTest(t)

			token, err := crypto.EncryptTrackingToken(tt.tokenPayload)
			require.NoError(t, err)

			req := httptest.NewRequest(http.MethodGet, "/r/"+token, nil)
			req.Header.Set("User-Agent", tt.userAgent)

			tt.setupExpectations(mockEmailService)

			w := httptest.NewRecorder()
			handler.handleEncryptedClick(w, req.WithContext(context.Background()))

			assert.Equal(t, tt.expectedStatusCode, w.Code)
			if tt.expectedRedirectTo != "" {
				assert.Empty(t, w.Header().Get("Location"))
				assert.Contains(t, w.Body.String(), tt.expectedRedirectTo)
			}
		})
	}

	t.Run("invalid token returns bad request", func(t *testing.T) {
		_, _, handler, _ := setupEmailHandlerTest(t)

		req := httptest.NewRequest(http.MethodGet, "/r/invalid-token", nil)
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0.0.0")

		w := httptest.NewRecorder()
		handler.handleEncryptedClick(w, req.WithContext(context.Background()))

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

func TestEmailHandler_HandleOpens(t *testing.T) {
	tests := []struct {
		name                string
		queryParams         map[string]string
		setupExpectations   func(*mocks.MockEmailServiceInterface)
		expectedStatusCode  int
		expectedBody        string
		expectedContentType string
	}{
		{
			name: "Success with all parameters",
			queryParams: map[string]string{
				"mid": "message-123",
				"wid": "workspace-123",
				"ts":  strconv.FormatInt(time.Now().Add(-10*time.Second).Unix(), 10), // 10 seconds ago
			},
			setupExpectations: func(mockEmailService *mocks.MockEmailServiceInterface) {
				mockEmailService.EXPECT().
					OpenEmail(gomock.Any(), "message-123", "workspace-123").
					Return(nil)
			},
			expectedStatusCode:  http.StatusOK,
			expectedContentType: "image/png",
		},
		{
			name: "Missing message ID",
			queryParams: map[string]string{
				"wid": "workspace-123",
			},
			setupExpectations:  func(*mocks.MockEmailServiceInterface) {},
			expectedStatusCode: http.StatusBadRequest,
			expectedBody:       "Missing message ID or workspace ID\n",
		},
		{
			name: "Missing workspace ID",
			queryParams: map[string]string{
				"mid": "message-123",
			},
			setupExpectations:  func(*mocks.MockEmailServiceInterface) {},
			expectedStatusCode: http.StatusBadRequest,
			expectedBody:       "Missing message ID or workspace ID\n",
		},
		{
			name:               "Missing both IDs",
			queryParams:        map[string]string{},
			setupExpectations:  func(*mocks.MockEmailServiceInterface) {},
			expectedStatusCode: http.StatusBadRequest,
			expectedBody:       "Missing message ID or workspace ID\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Setup - create fresh mocks for each test case
			mockEmailService, _, handler, _ := setupEmailHandlerTest(t)

			// Setup request
			req := httptest.NewRequest(http.MethodGet, "/opens", nil)
			q := req.URL.Query()
			for key, value := range tt.queryParams {
				q.Add(key, value)
			}
			req.URL.RawQuery = q.Encode()
			// Set a normal browser user-agent to pass bot detection
			req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0.0.0")

			// Setup expectations
			tt.setupExpectations(mockEmailService)

			// Create response recorder
			w := httptest.NewRecorder()

			// Call the handler
			handler.handleOpens(w, req.WithContext(context.Background()))

			// Assertions
			assert.Equal(t, tt.expectedStatusCode, w.Code)

			if tt.expectedBody != "" {
				assert.Equal(t, tt.expectedBody, w.Body.String())
			}

			if tt.expectedContentType != "" {
				assert.Equal(t, tt.expectedContentType, w.Header().Get("Content-Type"))
			}

			// If it's a successful response, verify it returned a transparent PNG
			if tt.expectedStatusCode == http.StatusOK {
				pixel, err := png.Decode(bytes.NewReader(w.Body.Bytes()))
				require.NoError(t, err)
				require.Equal(t, 1, pixel.Bounds().Dx())
				require.Equal(t, 1, pixel.Bounds().Dy())
				_, _, _, alpha := pixel.At(0, 0).RGBA()
				require.Zero(t, alpha)
				// Verify Cache-Control headers
				assert.Equal(t, "no-cache, no-store, must-revalidate", w.Header().Get("Cache-Control"))
				assert.Equal(t, "no-cache", w.Header().Get("Pragma"))
				assert.Equal(t, "0", w.Header().Get("Expires"))
			}
		})
	}
}

// TestEmailHandler_HandleTestEmailProvider_PermissionDenied pins that a denial
// answers 403 naming the missing grant, rather than the 200 {success:false}
// envelope a provider failure gets — nothing was sent, so it is not a test result.
func TestEmailHandler_HandleTestEmailProvider_PermissionDenied(t *testing.T) {
	mockService, _, handler, _ := setupEmailHandlerTest(t)

	mockService.EXPECT().
		TestEmailProvider(gomock.Any(), "workspace123", gomock.Any(), gomock.Any(), "test@example.com").
		Return(domain.NewPermissionError(
			domain.PermissionResourceTransactional,
			domain.PermissionTypeWrite,
			"Insufficient permissions: write access to transactional required",
		))

	reqBody, err := json.Marshal(domain.TestEmailProviderRequest{
		WorkspaceID: "workspace123",
		To:          "test@example.com",
		Provider: domain.EmailProvider{
			Kind:    domain.EmailProviderKindSMTP,
			Senders: []domain.EmailSender{domain.NewEmailSender("sender@example.com", "Test Sender")},
		},
	})
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/email.testProvider", bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.handleTestEmailProvider(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)

	var response map[string]interface{}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&response))
	assert.Equal(t, string(domain.PermissionResourceTransactional), response["resource"])
	assert.Equal(t, string(domain.PermissionTypeWrite), response["permission"])
}

func TestClickProofAndDestination(t *testing.T) {
	ctrl := gomock.NewController(t)
	mail := mocks.NewMockEmailServiceInterface(ctrl)
	workspaces := mocks.NewMockWorkspaceRepository(ctrl)
	workspaces.EXPECT().GetByID(gomock.Any(), "ws").Return(&domain.Workspace{Settings: domain.WorkspaceSettings{SecretKey: "workspace-key"}}, nil).Times(2)
	h := NewEmailHandler(mail, nil, pkgmocks.NewMockLogger(ctrl), "")
	h.ConfigureLinks(workspaces, "https://api.example.org")
	token, err := crypto.EncryptTrackingToken("msg\nws\n1234567890\nhttps://shop.example.org/cart")
	require.NoError(t, err)
	for _, key := range []string{"other-key", "workspace-key"} {
		verified := key == "workspace-key"
		mail.EXPECT().VisitLink(gomock.Any(), "msg", "ws", "https://shop.example.org/cart", gomock.Any()).Do(func(ctx context.Context, _, _, _, _ string) {
			require.Equal(t, verified, domain.IsVerifiedClick(ctx))
		}).Return(nil)
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/r/"+token+"."+crypto.ClickProof(key, token), nil)
		r.Header.Set("User-Agent", "Mozilla/5.0 Chrome/120.0.0.0")
		h.handleEncryptedClick(w, r)
		if verified {
			require.Equal(t, 303, w.Code)
		} else {
			require.Equal(t, 200, w.Code)
			require.Empty(t, w.Header().Get("Location"))
		}
	}
	for target, code := range map[string]int{"https://api.example.org/notification-center": 303, "https://api.example.org.evil.invalid/notification-center": 200, "javascript:alert(1)": 400, "https://example.org@bad.invalid/": 400} {
		w := httptest.NewRecorder()
		h.followLink(w, httptest.NewRequest("GET", "/", nil), target, false, nil)
		require.Equal(t, code, w.Code)
	}
}

// Fixtures issued by the previous 45.1 installation using only synthetic data.
func TestDeliveredLinks(t *testing.T) {
	const click = "4Wb-cLSvnRjYsObWcLgvoYZ-zGt8TFgKMJ3gg0z80ooA0ClnncmqB0nNWWUeBhNtq76d_e_iaURh68NCVYtxteVdIESHE3hJHmVJVnNfl39-ofUm1iWbGdIBvhNROu22JTU"
	const view = "NHO87oW2W8teiwOnpYBlBJFB5Yzi7oSxFFQFN03mHwaBSLd6CTyRqzqZsl8zkGt0_ma7cUoK_KeQ0axAgJwD9cR79OwyD-UdR4KALpI1vlbpdQFoVA"
	const key = "workspace-key"
	ctrl := gomock.NewController(t)
	mail := mocks.NewMockEmailServiceInterface(ctrl)
	spaces := mocks.NewMockWorkspaceRepository(ctrl)
	spaces.EXPECT().GetByID(gomock.Any(), "ws").Return(&domain.Workspace{ID: "ws", Settings: domain.WorkspaceSettings{SecretKey: key}}, nil).AnyTimes()
	handler := NewEmailHandler(mail, nil, pkgmocks.NewMockLogger(ctrl), "")
	handler.ConfigureLinks(spaces, "https://api.example.org")
	mail.EXPECT().VisitLink(gomock.Any(), "msg", "ws", "https://shop.example.org/cart", gomock.Any()).Do(func(ctx context.Context, _, _, _, _ string) { require.True(t, domain.IsVerifiedClick(ctx)) }).Return(nil)
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/r/"+click, nil)
	r.Header.Set("User-Agent", "Mozilla/5.0 Chrome/120.0.0.0")
	handler.handleEncryptedClick(w, r)
	require.Equal(t, 303, w.Code)
	require.Equal(t, "https://shop.example.org/cart", w.Header().Get("Location"))
	templates := mocks.NewMockTemplateRepository(ctrl)
	history := mocks.NewMockMessageHistoryRepository(ctrl)
	page := BrowserCopy("https://api.example.org", spaces, templates, history)
	read := func(token string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		page(rr, httptest.NewRequest("GET", "https://api.example.org/v/"+token, nil))
		return rr
	}
	require.Equal(t, 404, read(click).Code)
	source := `<mjml><mj-body><mj-section><mj-column><mj-text>Hello {{ name }} <a href="{{ view_in_browser_url }}">Reader</a> {{ tracking_opens_url }}</mj-text></mj-column></mj-section></mj-body></mjml>`
	broadcast := "bc"
	data := map[string]any{"name": "Sam", "view_in_browser_url": "https://news.example.org/v/" + view, "tracking_opens_url": "https://example.org/pixel"}
	msg := &domain.MessageHistory{ID: "msg", TemplateID: "tpl", TemplateVersion: 7, BroadcastID: &broadcast, MessageData: domain.MessageData{Data: data}}
	history.EXPECT().ListMessages(gomock.Any(), "ws", key, gomock.Any()).Return([]*domain.MessageHistory{msg}, "", nil)
	templates.EXPECT().GetTemplateByID(gomock.Any(), "ws", "tpl", int64(0)).Return(&domain.Template{Version: 8}, nil)
	templates.EXPECT().GetTemplateByID(gomock.Any(), "ws", "tpl", int64(7)).Return(&domain.Template{Version: 7, Email: &domain.EmailTemplate{EditorMode: domain.EditorModeCode, MjmlSource: &source}}, nil)
	got := read(view)
	require.Equal(t, 200, got.Code)
	require.Contains(t, got.Body.String(), "Hello Sam")
	require.NotContains(t, got.Body.String(), "example.org/pixel")
}
