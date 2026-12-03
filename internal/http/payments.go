package http

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/awiligar/api-ajarai/internal/config"
	"github.com/awiligar/api-ajarai/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type plusHandler struct {
	pool *pgxpool.Pool
	cfg  config.Config
}

type checkoutRequest struct {
	PlanCode string `json:"plan_code"`
}

type plusOrderResponse struct {
	OrderID   string        `json:"order_id"`
	Status    string        `json:"status"`
	AmountIDR int32         `json:"amount_idr"`
	Plan      plusOrderPlan `json:"plan"`
	CreatedAt string        `json:"created_at"`
	PaidAt    *string       `json:"paid_at"`
	ExpiresAt *string       `json:"expires_at"`
}

type plusOrderPlan struct {
	Code string            `json:"code"`
	Name map[string]string `json:"name"`
}

type midtransNotification struct {
	OrderID           string `json:"order_id"`
	StatusCode        string `json:"status_code"`
	GrossAmount       string `json:"gross_amount"`
	SignatureKey      string `json:"signature_key"`
	TransactionStatus string `json:"transaction_status"`
	FraudStatus       string `json:"fraud_status"`
}

type snapRequest struct {
	TransactionDetails snapTransactionDetails `json:"transaction_details"`
	CustomerDetails    snapCustomerDetails    `json:"customer_details"`
	ItemDetails        []snapItemDetail       `json:"item_details"`
	Callbacks          snapCallbacks          `json:"callbacks,omitempty"`
	Expiry             snapExpiry             `json:"expiry"`
}

type snapTransactionDetails struct {
	OrderID     string `json:"order_id"`
	GrossAmount int    `json:"gross_amount"`
}

type snapCustomerDetails struct {
	Email     string `json:"email"`
	FirstName string `json:"first_name,omitempty"`
	Phone     string `json:"phone,omitempty"`
}

type snapItemDetail struct {
	ID       string `json:"id"`
	Price    int    `json:"price"`
	Quantity int    `json:"quantity"`
	Name     string `json:"name"`
}

type snapCallbacks struct {
	Finish   string `json:"finish,omitempty"`
	Unfinish string `json:"unfinish,omitempty"`
	Error    string `json:"error,omitempty"`
}

type snapExpiry struct {
	Unit     string `json:"unit"`
	Duration int    `json:"duration"`
}

type snapResponse struct {
	Token       string `json:"token"`
	RedirectURL string `json:"redirect_url"`
}

func newPlusHandler(pool *pgxpool.Pool, cfg config.Config) *plusHandler {
	return &plusHandler{pool: pool, cfg: cfg}
}

func (h *plusHandler) listPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := db.New(h.pool).ListActivePlans(r.Context())
	if err != nil {
		log.Printf("list plans failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not list plans")
		return
	}

	items := make([]map[string]any, 0, len(plans))
	for _, plan := range plans {
		name, err := i18nMap(plan.Name)
		if err != nil {
			log.Printf("decode plan name failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not list plans")
			return
		}
		items = append(items, map[string]any{
			"id":            plan.ID.String(),
			"code":          plan.Code,
			"name":          name,
			"price_idr":     plan.PriceIdr,
			"duration_days": nullableInt32(plan.DurationDays),
			"created_at":    timestamptzString(plan.CreatedAt),
		})
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *plusHandler) checkout(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "authenticated identity missing")
		return
	}
	var request checkoutRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	request.PlanCode = strings.TrimSpace(request.PlanCode)
	if request.PlanCode == "" {
		writeError(w, http.StatusBadRequest, "plan_code is required")
		return
	}
	if h.cfg.MidtransServerKey == "" {
		writeError(w, http.StatusServiceUnavailable, "payment provider is not configured")
		return
	}

	queries := db.New(h.pool)
	plan, err := queries.GetActivePlanByCode(r.Context(), request.PlanCode)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "plan not found")
		return
	}
	if err != nil {
		log.Printf("get active plan failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create checkout")
		return
	}
	user, err := queries.GetCheckoutUser(r.Context(), userID)
	if err != nil {
		log.Printf("get checkout user failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create checkout")
		return
	}

	orderID, err := newUUID()
	if err != nil {
		log.Printf("generate order id failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create checkout")
		return
	}
	orderExpiresAt := time.Now().Add(time.Duration(h.cfg.MidtransExpiryDuration) * midtransExpiryDuration(h.cfg.MidtransExpiryUnit))
	order, err := queries.CreateOrder(r.Context(), db.CreateOrderParams{
		ID:        orderID,
		UserID:    userID,
		PlanID:    plan.ID,
		AmountIdr: int32(plan.PriceIdr),
		ExpiresAt: pgtype.Timestamptz{Time: orderExpiresAt, Valid: true},
	})
	if err != nil {
		log.Printf("create order failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create checkout")
		return
	}
	if err := queries.SetOrderProviderRef(r.Context(), db.SetOrderProviderRefParams{
		ID:          order.ID,
		ProviderRef: pgtype.Text{String: order.ID.String(), Valid: true},
	}); err != nil {
		log.Printf("set order provider ref failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create checkout")
		return
	}

	name, err := i18nMap(plan.Name)
	if err != nil {
		log.Printf("decode plan name failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create checkout")
		return
	}
	itemName := name["id"]
	if itemName == "" {
		itemName = name["en"]
	}
	requestBody := snapRequest{
		TransactionDetails: snapTransactionDetails{
			OrderID:     order.ID.String(),
			GrossAmount: int(plan.PriceIdr),
		},
		CustomerDetails: snapCustomerDetails{
			Email:     user.Email,
			FirstName: nullableTextValue(user.DisplayName),
		},
		ItemDetails: []snapItemDetail{{
			ID:       plan.Code,
			Price:    int(plan.PriceIdr),
			Quantity: 1,
			Name:     itemName,
		}},
		Expiry: snapExpiry{
			Unit:     h.cfg.MidtransExpiryUnit,
			Duration: h.cfg.MidtransExpiryDuration,
		},
	}
	if h.cfg.MidtransFinishURL != "" || h.cfg.MidtransUnfinishURL != "" || h.cfg.MidtransErrorURL != "" {
		requestBody.Callbacks = snapCallbacks{
			Finish:   h.cfg.MidtransFinishURL,
			Unfinish: h.cfg.MidtransUnfinishURL,
			Error:    h.cfg.MidtransErrorURL,
		}
	}

	snap, statusCode, err := h.createSnapTransaction(r.Context(), requestBody)
	if err != nil {
		log.Printf("create Midtrans transaction failed (status %d): %v", statusCode, err)
		if _, statusErr := queries.UpdateOrderStatus(r.Context(), db.UpdateOrderStatusParams{
			ID:     order.ID,
			Status: "failed",
		}); statusErr != nil {
			log.Printf("mark failed checkout order failed: %v", statusErr)
		}
		writeError(w, http.StatusBadGateway, "could not create payment transaction")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"order_id":     order.ID.String(),
		"status":       "pending",
		"amount_idr":   plan.PriceIdr,
		"expires_at":   timestamptzString(order.ExpiresAt),
		"snap_token":   snap.Token,
		"redirect_url": snap.RedirectURL,
	})
}

func (h *plusHandler) membership(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "authenticated identity missing")
		return
	}
	membership, err := db.New(h.pool).GetActiveMembership(r.Context(), userID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusOK, map[string]any{"is_plus": false})
		return
	}
	if err != nil {
		log.Printf("get active membership failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get membership")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"is_plus":   true,
		"id":        membership.ID.String(),
		"source":    membership.Source,
		"starts_at": timestamptzString(membership.StartsAt),
		"ends_at":   nullableTimestamptzString(membership.EndsAt),
	})
}

func (h *plusHandler) order(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "authenticated identity missing")
		return
	}
	var orderID pgtype.UUID
	if err := orderID.Scan(chi.URLParam(r, "orderID")); err != nil {
		writeError(w, http.StatusBadRequest, "invalid order id")
		return
	}

	order, err := db.New(h.pool).GetOrderForUser(r.Context(), db.GetOrderForUserParams{
		ID:     orderID,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "order not found")
		return
	}
	if err != nil {
		log.Printf("get order for user failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get order")
		return
	}
	planName, err := i18nMap(order.PlanName)
	if err != nil {
		log.Printf("decode order plan name failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get order")
		return
	}

	writeJSON(w, http.StatusOK, plusOrderResponse{
		OrderID:   order.ID.String(),
		Status:    order.Status,
		AmountIDR: order.AmountIdr,
		Plan: plusOrderPlan{
			Code: order.PlanCode,
			Name: planName,
		},
		CreatedAt: timestamptzString(order.CreatedAt),
		PaidAt:    nullableTimestamptzString(order.PaidAt),
		ExpiresAt: nullableTimestamptzString(order.ExpiresAt),
	})
}

func (h *plusHandler) webhook(w http.ResponseWriter, r *http.Request) {
	if h.cfg.MidtransSignatureSecret == "" {
		writeError(w, http.StatusServiceUnavailable, "payment provider is not configured")
		return
	}
	var notification midtransNotification
	if err := decodeWebhookJSON(w, r, &notification); err != nil {
		writeError(w, http.StatusBadRequest, "invalid notification")
		return
	}

	expectedSignature := sha512Sum(notification.OrderID + notification.StatusCode + notification.GrossAmount + h.cfg.MidtransSignatureSecret)
	if subtle.ConstantTimeCompare([]byte(expectedSignature), []byte(notification.SignatureKey)) != 1 {
		writeError(w, http.StatusUnauthorized, "invalid notification signature")
		return
	}
	if notification.OrderID == "" {
		writeError(w, http.StatusBadRequest, "invalid notification")
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		log.Printf("begin payment webhook transaction failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not process notification")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	queries := db.New(tx)

	order, err := queries.GetOrderByProviderRef(r.Context(), pgtype.Text{
		String: notification.OrderID,
		Valid:  true,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ignored"})
		return
	}
	if err != nil {
		log.Printf("get order for Midtrans notification failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not process notification")
		return
	}
	if !midtransAmountMatches(notification.GrossAmount, order.AmountIdr) {
		log.Printf("Midtrans notification amount mismatch for order %s", notification.OrderID)
		writeError(w, http.StatusBadRequest, "invalid notification")
		return
	}

	eventID := notification.OrderID + ":" + notification.StatusCode + ":" + notification.GrossAmount + ":" + notification.TransactionStatus
	payload, err := json.Marshal(notification)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not process notification")
		return
	}
	if err := queries.CreatePaymentEvent(r.Context(), db.CreatePaymentEventParams{
		EventID: eventID,
		OrderID: order.ID,
		Payload: payload,
	}); err != nil {
		log.Printf("create payment event failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not process notification")
		return
	}

	orderStatus := midtransOrderStatus(notification.TransactionStatus, notification.FraudStatus)
	rowsAffected, err := queries.UpdateOrderStatus(r.Context(), db.UpdateOrderStatusParams{
		ID:     order.ID,
		Status: orderStatus,
	})
	if err != nil {
		log.Printf("update order status failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not process notification")
		return
	}
	if rowsAffected == 0 {
		if err := tx.Commit(r.Context()); err != nil {
			log.Printf("commit ignored payment notification failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not process notification")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ignored"})
		return
	}
	switch orderStatus {
	case "paid":
		if err := queries.CreateMembershipFromOrder(r.Context(), order.ID); err != nil {
			log.Printf("create membership from order failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not process notification")
			return
		}
	case "refunded", "failed", "expired":
		if err := queries.RevokeMembershipByOrder(r.Context(), order.ID); err != nil {
			log.Printf("revoke membership failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not process notification")
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit payment webhook transaction failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not process notification")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *plusHandler) createSnapTransaction(ctx context.Context, body snapRequest) (snapResponse, int, error) {
	apiURL := "https://app.sandbox.midtrans.com/snap/v1/transactions"
	if h.cfg.MidtransEnvironment == "production" {
		apiURL = "https://app.midtrans.com/snap/v1/transactions"
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return snapResponse{}, 0, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(payload))
	if err != nil {
		return snapResponse{}, 0, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.SetBasicAuth(h.cfg.MidtransServerKey, "")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return snapResponse{}, 0, err
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return snapResponse{}, response.StatusCode, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return snapResponse{}, response.StatusCode, fmt.Errorf("Midtrans returned status %d", response.StatusCode)
	}
	var snap snapResponse
	if err := json.Unmarshal(responseBody, &snap); err != nil {
		return snapResponse{}, response.StatusCode, err
	}
	if snap.Token == "" || snap.RedirectURL == "" {
		return snapResponse{}, response.StatusCode, errors.New("Midtrans returned incomplete transaction")
	}
	return snap, response.StatusCode, nil
}

func midtransOrderStatus(transactionStatus, fraudStatus string) string {
	switch transactionStatus {
	case "capture":
		if fraudStatus == "accept" {
			return "paid"
		}
		if fraudStatus == "deny" {
			return "failed"
		}
		return "pending"
	case "settlement":
		return "paid"
	case "pending":
		return "pending"
	case "deny", "failure", "cancel":
		return "failed"
	case "expire":
		return "expired"
	case "refund", "partial_refund", "partial refund":
		return "refunded"
	default:
		return "pending"
	}
}

func sha512Sum(value string) string {
	sum := sha512.Sum512([]byte(value))
	return hex.EncodeToString(sum[:])
}

func midtransAmountMatches(grossAmount string, expected int32) bool {
	whole, fraction, hasFraction := strings.Cut(grossAmount, ".")
	if whole == "" || (hasFraction && fraction == "") {
		return false
	}
	for _, digit := range whole {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	for _, digit := range fraction {
		if digit < '0' || digit > '9' {
			return false
		}
		if digit != '0' {
			return false
		}
	}
	amount, err := strconv.ParseInt(whole, 10, 64)
	return err == nil && amount == int64(expected)
}

func midtransExpiryDuration(unit string) time.Duration {
	switch unit {
	case "minute":
		return time.Minute
	case "day":
		return 24 * time.Hour
	default:
		return time.Hour
	}
}

func newUUID() (pgtype.UUID, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return pgtype.UUID{}, err
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	return pgtype.UUID{Bytes: bytes, Valid: true}, nil
}

func i18nMap(value []byte) (map[string]string, error) {
	result := map[string]string{}
	if err := json.Unmarshal(value, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func nullableInt32(value pgtype.Int4) any {
	if !value.Valid {
		return nil
	}
	return value.Int32
}

func nullableTextValue(value pgtype.Text) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func timestamptzString(value pgtype.Timestamptz) string {
	if !value.Valid {
		return ""
	}
	return value.Time.UTC().Format(time.RFC3339)
}

func nullableTimestamptzString(value pgtype.Timestamptz) *string {
	if !value.Valid {
		return nil
	}
	formatted := timestamptzString(value)
	return &formatted
}

func decodeWebhookJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("notification must contain one JSON value")
	}
	return nil
}
