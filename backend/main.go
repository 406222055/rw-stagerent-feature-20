package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const listenAddr = "127.0.0.1:3417"

var baseDir = detectBaseDir()

type OrderStatus string

const (
	StatusReserved OrderStatus = "reserved"
	StatusOutbound OrderStatus = "outbound"
	StatusReturned OrderStatus = "returned"
	StatusSettled  OrderStatus = "settled"
	StatusCanceled OrderStatus = "canceled"
)

type Equipment struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Stock          int     `json:"stock"`
	Available      int     `json:"available"`
	DailyRate      float64 `json:"dailyRate"`
	ReplacementFee float64 `json:"replacementFee"`
}

type EquipmentLine struct {
	EquipmentID string `json:"equipmentId"`
	Quantity    int    `json:"quantity"`
}

type ChargeLine struct {
	Label  string  `json:"label"`
	Amount float64 `json:"amount"`
}

type Event struct {
	At     string `json:"at"`
	Action string `json:"action"`
	Note   string `json:"note"`
}

type PaymentStatus string

const (
	PaymentUnconfirmed PaymentStatus = "unconfirmed"
	PaymentConfirmed   PaymentStatus = "confirmed"
)

type PaymentRecord struct {
	ID             string  `json:"id"`
	OrderID        string  `json:"orderId"`
	ReceivedAmount float64 `json:"receivedAmount"`
	PaymentDate    string  `json:"paymentDate"`
	Difference     float64 `json:"difference"`
	Remark         string  `json:"remark"`
	CreatedAt      string  `json:"createdAt"`
}

type CorrectionRequest struct {
	ID               string  `json:"id"`
	OrderID          string  `json:"orderId"`
	OriginalReceived float64 `json:"originalReceived"`
	NewReceived      float64 `json:"newReceived"`
	Reason           string  `json:"reason"`
	Status           string  `json:"status"`
	CreatedAt        string  `json:"createdAt"`
	ApprovedAt       string  `json:"approvedAt"`
}

type Order struct {
	ID             string          `json:"id"`
	ClientName     string          `json:"clientName"`
	EventName      string          `json:"eventName"`
	StartDate      string          `json:"startDate"`
	EndDate        string          `json:"endDate"`
	Status         OrderStatus     `json:"status"`
	Deposit        float64         `json:"deposit"`
	TransportFee   float64         `json:"transportFee"`
	SetupFee       float64         `json:"setupFee"`
	Discount       float64         `json:"discount"`
	Lines          []EquipmentLine `json:"lines"`
	Charges        []ChargeLine    `json:"charges"`
	DamageFee      float64         `json:"damageFee"`
	OverdueFee     float64         `json:"overdueFee"`
	RefundAmount   float64         `json:"refundAmount"`
	PayableAmount  float64         `json:"payableAmount"`
	CancelFee      float64         `json:"cancelFee"`
	SettlementNote string          `json:"settlementNote"`
	Events         []Event         `json:"events"`
	CreatedAt      string          `json:"createdAt"`
	UpdatedAt      string          `json:"updatedAt"`
	PaymentStatus  PaymentStatus   `json:"paymentStatus"`
	ReceivedAmount float64         `json:"receivedAmount"`
	PaymentDate    string          `json:"paymentDate"`
	PaymentRemark  string          `json:"paymentRemark"`
}

type StoreData struct {
	NextID             int                 `json:"nextId"`
	Inventory          []Equipment         `json:"inventory"`
	Orders             []Order             `json:"orders"`
	PaymentRecords     []PaymentRecord     `json:"paymentRecords"`
	CorrectionRequests []CorrectionRequest `json:"correctionRequests"`
	NextPaymentID      int                 `json:"nextPaymentId"`
	NextCorrectionID   int                 `json:"nextCorrectionId"`
}

type App struct {
	mu       sync.Mutex
	dataPath string
	data     StoreData
}

type CreateOrderRequest struct {
	ClientName   string          `json:"clientName"`
	EventName    string          `json:"eventName"`
	StartDate    string          `json:"startDate"`
	EndDate      string          `json:"endDate"`
	Deposit      float64         `json:"deposit"`
	TransportFee float64         `json:"transportFee"`
	SetupFee     float64         `json:"setupFee"`
	Discount     float64         `json:"discount"`
	Lines        []EquipmentLine `json:"lines"`
}

type ReturnRequest struct {
	DamagedItems []EquipmentLine `json:"damagedItems"`
	ActualReturn string          `json:"actualReturn"`
	Note         string          `json:"note"`
}

type SettleRequest struct {
	Note string `json:"note"`
}

type CancelRequest struct {
	Reason string  `json:"reason"`
	Fee    float64 `json:"fee"`
}

type Dashboard struct {
	ActiveOrders    int     `json:"activeOrders"`
	ToSettle        int     `json:"toSettle"`
	MonthlyDue      float64 `json:"monthlyDue"`
	DepositHeld     float64 `json:"depositHeld"`
	UnconfirmedPaid int     `json:"unconfirmedPaid"`
}

type Overview struct {
	Inventory          []Equipment         `json:"inventory"`
	Orders             []Order             `json:"orders"`
	Dashboard          Dashboard           `json:"dashboard"`
	PaymentRecords     []PaymentRecord     `json:"paymentRecords"`
	CorrectionRequests []CorrectionRequest `json:"correctionRequests"`
}

type ConfirmPaymentRequest struct {
	OrderID        string  `json:"orderId"`
	ReceivedAmount float64 `json:"receivedAmount"`
	PaymentDate    string  `json:"paymentDate"`
	Remark         string  `json:"remark"`
}

type BatchConfirmPaymentRequest struct {
	Items []ConfirmPaymentRequest `json:"items"`
}

type CorrectionRequestReq struct {
	OrderID     string  `json:"orderId"`
	NewReceived float64 `json:"newReceived"`
	Reason      string  `json:"reason"`
}

type ApproveCorrectionRequest struct {
	Approved bool   `json:"approved"`
	Note     string `json:"note"`
}

type ReconciliationSummary struct {
	Month              string  `json:"month"`
	TotalReceivable    float64 `json:"totalReceivable"`
	TotalReceived      float64 `json:"totalReceived"`
	OutstandingBalance float64 `json:"outstandingBalance"`
	ConfirmedCount     int     `json:"confirmedCount"`
	UnconfirmedCount   int     `json:"unconfirmedCount"`
	ShortageCount      int     `json:"shortageCount"`
	Orders             []Order `json:"orders"`
}

func main() {
	initLog()
	app, err := NewApp()
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/overview", app.handleOverview)
	mux.HandleFunc("/api/orders", app.handleOrders)
	mux.HandleFunc("/api/orders/", app.handleOrderAction)
	mux.HandleFunc("/api/payments/confirm", app.handleConfirmPayment)
	mux.HandleFunc("/api/payments/batch-confirm", app.handleBatchConfirmPayment)
	mux.HandleFunc("/api/payments/reconciliation", app.handleReconciliation)
	mux.HandleFunc("/api/corrections", app.handleCorrections)
	mux.HandleFunc("/api/corrections/", app.handleCorrectionAction)
	mux.Handle("/", http.FileServer(http.Dir(filepath.Join(baseDir, "..", "frontend"))))
	log.Printf("stage-rent listening on http://%s", listenAddr)
	if err := http.ListenAndServe(listenAddr, mux); err != nil {
		_ = os.WriteFile("backend-fatal.log", []byte(err.Error()), 0644)
		log.Fatal(err)
	}
}

func initLog() {
	file, err := os.OpenFile(filepath.Join(baseDir, "backend.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(file, os.Stderr))
}

func detectBaseDir() string {
	exePath, err := os.Executable()
	if err == nil {
		return filepath.Dir(exePath)
	}
	wd, err := os.Getwd()
	if err == nil {
		return wd
	}
	return "."
}

func NewApp() (*App, error) {
	path := filepath.Join(baseDir, "stage_rent_data.json")
	app := &App{dataPath: path}
	if err := app.load(); err != nil {
		return nil, err
	}
	return app, nil
}

func (a *App) load() error {
	bytes, err := os.ReadFile(a.dataPath)
	if errors.Is(err, os.ErrNotExist) {
		a.data = seedData()
		return a.saveLocked()
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(bytes, &a.data); err != nil {
		return err
	}
	if a.data.NextID == 0 {
		a.data.NextID = len(a.data.Orders) + 1
	}
	if a.data.NextPaymentID == 0 {
		a.data.NextPaymentID = len(a.data.PaymentRecords) + 1
	}
	if a.data.NextCorrectionID == 0 {
		a.data.NextCorrectionID = len(a.data.CorrectionRequests) + 1
	}
	return nil
}

func (a *App) saveLocked() error {
	bytes, err := json.MarshalIndent(a.data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(a.dataPath, bytes, 0644)
}

func seedData() StoreData {
	now := time.Now().Format(time.RFC3339)
	return StoreData{
		NextID:           3,
		NextPaymentID:    1,
		NextCorrectionID: 1,
		Inventory: []Equipment{
			{ID: "truss-01", Name: "铝合金灯架套装", Stock: 18, Available: 16, DailyRate: 320, ReplacementFee: 1800},
			{ID: "beam-01", Name: "光束灯", Stock: 30, Available: 26, DailyRate: 180, ReplacementFee: 2600},
			{ID: "audio-01", Name: "线阵音响", Stock: 12, Available: 10, DailyRate: 450, ReplacementFee: 5200},
			{ID: "led-01", Name: "LED 屏模块", Stock: 60, Available: 52, DailyRate: 90, ReplacementFee: 900},
		},
		Orders: []Order{
			{
				ID: "SR-0001", ClientName: "青橙会展", EventName: "新品发布会", StartDate: todayPlus(1), EndDate: todayPlus(3),
				Status: StatusOutbound, Deposit: 6000, TransportFee: 800, SetupFee: 1500, Discount: 300,
				Lines:     []EquipmentLine{{EquipmentID: "truss-01", Quantity: 2}, {EquipmentID: "beam-01", Quantity: 4}},
				CreatedAt: now, UpdatedAt: now, PaymentStatus: PaymentUnconfirmed,
				Events: []Event{{At: now, Action: "创建订单", Note: "客户已支付押金"}, {At: now, Action: "确认出库", Note: "设备已锁定库存"}},
			},
			{
				ID: "SR-0002", ClientName: "南桥剧场", EventName: "小剧场巡演", StartDate: todayPlus(-4), EndDate: todayPlus(-2),
				Status: StatusReturned, Deposit: 9000, TransportFee: 1200, SetupFee: 2600, Discount: 0,
				Lines:     []EquipmentLine{{EquipmentID: "audio-01", Quantity: 2}, {EquipmentID: "led-01", Quantity: 8}},
				DamageFee: 900, OverdueFee: 0, CreatedAt: now, UpdatedAt: now, PaymentStatus: PaymentUnconfirmed,
				Events: []Event{{At: now, Action: "创建订单", Note: "巡演设备租赁"}, {At: now, Action: "确认出库", Note: "现场已签收"}, {At: now, Action: "归还登记", Note: "1 块 LED 屏模块破损"}},
			},
		},
		PaymentRecords:     []PaymentRecord{},
		CorrectionRequests: []CorrectionRequest{},
	}
}

func todayPlus(days int) string {
	return time.Now().AddDate(0, 0, days).Format("2006-01-02")
}

func (a *App) handleOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.recalculateAllLocked()
	writeJSON(w, Overview{
		Inventory:          a.data.Inventory,
		Orders:             sortedOrders(a.data.Orders),
		Dashboard:          a.dashboardLocked(),
		PaymentRecords:     a.data.PaymentRecords,
		CorrectionRequests: a.data.CorrectionRequests,
	})
}

func (a *App) handleOrders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	var req CreateOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	order, err := a.createOrderLocked(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, order)
}

func (a *App) handleOrderAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/orders/"), "/")
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "订单操作不存在")
		return
	}
	id, action := parts[0], parts[1]
	a.mu.Lock()
	defer a.mu.Unlock()
	index := a.findOrderIndexLocked(id)
	if index < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	var err error
	switch action {
	case "outbound":
		err = a.outboundLocked(index)
	case "return":
		var req ReturnRequest
		if decodeErr := json.NewDecoder(r.Body).Decode(&req); decodeErr != nil {
			writeError(w, http.StatusBadRequest, "请求格式不正确")
			return
		}
		err = a.returnLocked(index, req)
	case "settle":
		var req SettleRequest
		if decodeErr := json.NewDecoder(r.Body).Decode(&req); decodeErr != nil {
			writeError(w, http.StatusBadRequest, "请求格式不正确")
			return
		}
		err = a.settleLocked(index, req)
	case "cancel":
		var req CancelRequest
		if decodeErr := json.NewDecoder(r.Body).Decode(&req); decodeErr != nil {
			writeError(w, http.StatusBadRequest, "请求格式不正确")
			return
		}
		err = a.cancelLocked(index, req)
	default:
		writeError(w, http.StatusNotFound, "订单操作不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, a.data.Orders[index])
}

func (a *App) createOrderLocked(req CreateOrderRequest) (Order, error) {
	if strings.TrimSpace(req.ClientName) == "" || strings.TrimSpace(req.EventName) == "" {
		return Order{}, errors.New("客户和活动名称不能为空")
	}
	if _, err := rentalDays(req.StartDate, req.EndDate); err != nil {
		return Order{}, err
	}
	if len(req.Lines) == 0 {
		return Order{}, errors.New("至少选择一种设备")
	}
	if req.Deposit < 0 || req.TransportFee < 0 || req.SetupFee < 0 || req.Discount < 0 {
		return Order{}, errors.New("金额不能为负数")
	}
	for _, line := range req.Lines {
		if line.Quantity <= 0 {
			return Order{}, errors.New("设备数量必须大于 0")
		}
		eq := a.findEquipmentLocked(line.EquipmentID)
		if eq == nil {
			return Order{}, fmt.Errorf("设备 %s 不存在", line.EquipmentID)
		}
		if eq.Available < line.Quantity {
			return Order{}, fmt.Errorf("%s 可用库存不足", eq.Name)
		}
	}
	now := time.Now().Format(time.RFC3339)
	order := Order{
		ID: fmt.Sprintf("SR-%04d", a.data.NextID), ClientName: strings.TrimSpace(req.ClientName), EventName: strings.TrimSpace(req.EventName),
		StartDate: req.StartDate, EndDate: req.EndDate, Status: StatusReserved, Deposit: round(req.Deposit), TransportFee: round(req.TransportFee),
		SetupFee: round(req.SetupFee), Discount: round(req.Discount), Lines: normalizeLines(req.Lines), CreatedAt: now, UpdatedAt: now,
		Events: []Event{{At: now, Action: "创建订单", Note: "订单待出库，库存尚未扣减"}},
	}
	a.data.NextID++
	a.recalculateOrderLocked(&order)
	a.data.Orders = append(a.data.Orders, order)
	if err := a.saveLocked(); err != nil {
		return Order{}, err
	}
	return order, nil
}

func (a *App) outboundLocked(index int) error {
	order := &a.data.Orders[index]
	if order.Status != StatusReserved {
		return errors.New("只有待出库订单可以确认出库")
	}
	for _, line := range order.Lines {
		eq := a.findEquipmentLocked(line.EquipmentID)
		if eq == nil || eq.Available < line.Quantity {
			return errors.New("库存不足，不能出库")
		}
	}
	for _, line := range order.Lines {
		eq := a.findEquipmentLocked(line.EquipmentID)
		eq.Available -= line.Quantity
	}
	a.updateStatusLocked(order, StatusOutbound, "确认出库", "设备已锁定库存")
	return a.saveLocked()
}

func (a *App) returnLocked(index int, req ReturnRequest) error {
	order := &a.data.Orders[index]
	if order.Status != StatusOutbound {
		return errors.New("只有已出库订单可以登记归还")
	}
	damageFee := 0.0
	for _, damaged := range normalizeLines(req.DamagedItems) {
		if damaged.Quantity < 0 {
			return errors.New("损坏数量不能为负数")
		}
		orderedQty := lineQuantity(order.Lines, damaged.EquipmentID)
		if orderedQty == 0 || damaged.Quantity > orderedQty {
			return errors.New("损坏数量不能超过订单设备数量")
		}
		eq := a.findEquipmentLocked(damaged.EquipmentID)
		if eq == nil {
			return errors.New("损坏设备不存在")
		}
		damageFee += float64(damaged.Quantity) * eq.ReplacementFee
	}
	for _, line := range order.Lines {
		eq := a.findEquipmentLocked(line.EquipmentID)
		if eq != nil {
			eq.Available += line.Quantity
			if eq.Available > eq.Stock {
				eq.Available = eq.Stock
			}
		}
	}
	order.DamageFee = round(damageFee)
	order.OverdueFee = round(a.calculateOverdueLocked(order, req.ActualReturn))
	note := strings.TrimSpace(req.Note)
	if note == "" {
		note = "设备已归还，库存已恢复"
	}
	a.updateStatusLocked(order, StatusReturned, "归还登记", note)
	a.recalculateOrderLocked(order)
	return a.saveLocked()
}

func (a *App) settleLocked(index int, req SettleRequest) error {
	order := &a.data.Orders[index]
	if order.Status != StatusReturned {
		return errors.New("只有已归还订单可以结算")
	}
	order.SettlementNote = strings.TrimSpace(req.Note)
	order.PaymentStatus = PaymentUnconfirmed
	a.recalculateOrderLocked(order)
	a.updateStatusLocked(order, StatusSettled, "完成结算", "已计算应收和押金退还，待收款确认")
	return a.saveLocked()
}

func (a *App) cancelLocked(index int, req CancelRequest) error {
	order := &a.data.Orders[index]
	if order.Status == StatusSettled || order.Status == StatusCanceled {
		return errors.New("已结算或已取消订单不能再次取消")
	}
	if req.Fee < 0 || req.Fee > order.Deposit {
		return errors.New("取消费不能为负，也不能超过押金")
	}
	if order.Status == StatusOutbound {
		for _, line := range order.Lines {
			eq := a.findEquipmentLocked(line.EquipmentID)
			if eq != nil {
				eq.Available += line.Quantity
				if eq.Available > eq.Stock {
					eq.Available = eq.Stock
				}
			}
		}
	}
	order.CancelFee = round(req.Fee)
	order.RefundAmount = round(order.Deposit - order.CancelFee)
	order.PayableAmount = order.CancelFee
	note := strings.TrimSpace(req.Reason)
	if note == "" {
		note = "客户取消，库存已回滚"
	}
	a.updateStatusLocked(order, StatusCanceled, "取消订单", note)
	return a.saveLocked()
}

func (a *App) recalculateAllLocked() {
	for i := range a.data.Orders {
		a.recalculateOrderLocked(&a.data.Orders[i])
	}
}

func (a *App) recalculateOrderLocked(order *Order) {
	days, err := rentalDays(order.StartDate, order.EndDate)
	if err != nil {
		days = 1
	}
	rent := 0.0
	for _, line := range order.Lines {
		eq := a.findEquipmentLocked(line.EquipmentID)
		if eq != nil {
			rent += eq.DailyRate * float64(line.Quantity) * float64(days)
		}
	}
	subtotal := rent + order.TransportFee + order.SetupFee + order.DamageFee + order.OverdueFee - order.Discount
	if subtotal < 0 {
		subtotal = 0
	}
	order.Charges = []ChargeLine{
		{Label: "设备租金", Amount: round(rent)},
		{Label: "运输费", Amount: round(order.TransportFee)},
		{Label: "搭建费", Amount: round(order.SetupFee)},
		{Label: "损耗扣款", Amount: round(order.DamageFee)},
		{Label: "逾期费", Amount: round(order.OverdueFee)},
		{Label: "优惠减免", Amount: -round(order.Discount)},
	}
	if order.Status == StatusCanceled {
		order.PayableAmount = order.CancelFee
		order.RefundAmount = round(order.Deposit - order.CancelFee)
		return
	}
	order.PayableAmount = round(subtotal)
	if order.Status == StatusSettled || order.Status == StatusReturned {
		order.RefundAmount = round(order.Deposit - order.PayableAmount)
		if order.RefundAmount < 0 {
			order.RefundAmount = 0
		}
	}
}

func (a *App) calculateOverdueLocked(order *Order, actualReturn string) float64 {
	if actualReturn == "" {
		actualReturn = time.Now().Format("2006-01-02")
	}
	end, err1 := time.Parse("2006-01-02", order.EndDate)
	actual, err2 := time.Parse("2006-01-02", actualReturn)
	if err1 != nil || err2 != nil || !actual.After(end) {
		return 0
	}
	days := int(actual.Sub(end).Hours() / 24)
	baseDaily := 0.0
	for _, line := range order.Lines {
		eq := a.findEquipmentLocked(line.EquipmentID)
		if eq != nil {
			baseDaily += eq.DailyRate * float64(line.Quantity)
		}
	}
	return baseDaily * float64(days) * 1.2
}

func (a *App) dashboardLocked() Dashboard {
	var d Dashboard
	for _, order := range a.data.Orders {
		switch order.Status {
		case StatusReserved, StatusOutbound:
			d.ActiveOrders++
			d.DepositHeld += order.Deposit
		case StatusReturned:
			d.ToSettle++
			d.MonthlyDue += order.PayableAmount
		case StatusSettled:
			d.MonthlyDue += order.PayableAmount
			if order.PaymentStatus == PaymentUnconfirmed {
				d.UnconfirmedPaid++
			}
		}
	}
	d.MonthlyDue = round(d.MonthlyDue)
	d.DepositHeld = round(d.DepositHeld)
	return d
}

func (a *App) findEquipmentLocked(id string) *Equipment {
	for i := range a.data.Inventory {
		if a.data.Inventory[i].ID == id {
			return &a.data.Inventory[i]
		}
	}
	return nil
}

func (a *App) findOrderIndexLocked(id string) int {
	for i := range a.data.Orders {
		if a.data.Orders[i].ID == id {
			return i
		}
	}
	return -1
}

func (a *App) updateStatusLocked(order *Order, status OrderStatus, action, note string) {
	order.Status = status
	order.UpdatedAt = time.Now().Format(time.RFC3339)
	order.Events = append(order.Events, Event{At: order.UpdatedAt, Action: action, Note: note})
}

func rentalDays(startDate, endDate string) (int, error) {
	start, err := time.Parse("2006-01-02", startDate)
	if err != nil {
		return 0, errors.New("开始日期格式不正确")
	}
	end, err := time.Parse("2006-01-02", endDate)
	if err != nil {
		return 0, errors.New("结束日期格式不正确")
	}
	if end.Before(start) {
		return 0, errors.New("结束日期不能早于开始日期")
	}
	return int(end.Sub(start).Hours()/24) + 1, nil
}

func normalizeLines(lines []EquipmentLine) []EquipmentLine {
	merged := map[string]int{}
	for _, line := range lines {
		if line.Quantity > 0 {
			merged[line.EquipmentID] += line.Quantity
		}
	}
	out := make([]EquipmentLine, 0, len(merged))
	for id, qty := range merged {
		out = append(out, EquipmentLine{EquipmentID: id, Quantity: qty})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].EquipmentID < out[j].EquipmentID })
	return out
}

func lineQuantity(lines []EquipmentLine, id string) int {
	for _, line := range lines {
		if line.EquipmentID == id {
			return line.Quantity
		}
	}
	return 0
}

func sortedOrders(orders []Order) []Order {
	copied := append([]Order(nil), orders...)
	sort.Slice(copied, func(i, j int) bool { return copied[i].ID > copied[j].ID })
	return copied
}

func round(v float64) float64 {
	return math.Round(v*100) / 100
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func parseAmount(value string) float64 {
	amount, _ := strconv.ParseFloat(value, 64)
	return amount
}

func (a *App) handleConfirmPayment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	var req ConfirmPaymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.confirmPaymentLocked(req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存失败")
		return
	}
	index := a.findOrderIndexLocked(req.OrderID)
	writeJSON(w, a.data.Orders[index])
}

func (a *App) confirmPaymentLocked(req ConfirmPaymentRequest) error {
	index := a.findOrderIndexLocked(req.OrderID)
	if index < 0 {
		return errors.New("订单不存在")
	}
	order := &a.data.Orders[index]
	if order.Status != StatusSettled {
		return errors.New("只有已结算订单可以确认收款")
	}
	if order.PaymentStatus == PaymentConfirmed {
		return errors.New("该订单已确认收款，如需修改请走修正申请流程")
	}
	if req.ReceivedAmount < 0 {
		return errors.New("实收金额不能为负数")
	}
	if req.PaymentDate == "" {
		req.PaymentDate = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", req.PaymentDate); err != nil {
		return errors.New("收款日期格式不正确")
	}
	difference := round(req.ReceivedAmount - order.PayableAmount)
	order.ReceivedAmount = round(req.ReceivedAmount)
	order.PaymentDate = req.PaymentDate
	order.PaymentRemark = strings.TrimSpace(req.Remark)
	order.PaymentStatus = PaymentConfirmed
	now := time.Now().Format(time.RFC3339)
	order.UpdatedAt = now
	order.Events = append(order.Events, Event{
		At:     now,
		Action: "收款确认",
		Note:   fmt.Sprintf("实收 %s，应收 %s，差额 %s", formatMoney(req.ReceivedAmount), formatMoney(order.PayableAmount), formatMoney(difference)),
	})
	record := PaymentRecord{
		ID:             fmt.Sprintf("PAY-%04d", a.data.NextPaymentID),
		OrderID:        req.OrderID,
		ReceivedAmount: round(req.ReceivedAmount),
		PaymentDate:    req.PaymentDate,
		Difference:     difference,
		Remark:         strings.TrimSpace(req.Remark),
		CreatedAt:      now,
	}
	a.data.PaymentRecords = append(a.data.PaymentRecords, record)
	a.data.NextPaymentID++
	return nil
}

func (a *App) handleBatchConfirmPayment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	var req BatchConfirmPaymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var errorsList []string
	for i, item := range req.Items {
		index := a.findOrderIndexLocked(item.OrderID)
		if index < 0 {
			errorsList = append(errorsList, fmt.Sprintf("第%d项：订单 %s 不存在", i+1, item.OrderID))
			continue
		}
		order := a.data.Orders[index]
		if order.Status != StatusSettled {
			errorsList = append(errorsList, fmt.Sprintf("第%d项：订单 %s 不是已结算状态", i+1, item.OrderID))
			continue
		}
		if order.PaymentStatus == PaymentConfirmed {
			errorsList = append(errorsList, fmt.Sprintf("第%d项：订单 %s 已确认收款", i+1, item.OrderID))
			continue
		}
		if item.ReceivedAmount <= 0 {
			errorsList = append(errorsList, fmt.Sprintf("第%d项：订单 %s 未填写实收金额", i+1, item.OrderID))
			continue
		}
	}
	if len(errorsList) > 0 {
		writeJSON(w, map[string]interface{}{
			"success": false,
			"errors":  errorsList,
		})
		return
	}
	for _, item := range req.Items {
		if err := a.confirmPaymentLocked(item); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存失败")
		return
	}
	writeJSON(w, map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("成功确认 %d 笔收款", len(req.Items)),
	})
}

func (a *App) handleReconciliation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	month := r.URL.Query().Get("month")
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	if _, err := time.Parse("2006-01", month); err != nil {
		writeError(w, http.StatusBadRequest, "月份格式不正确，请使用 YYYY-MM 格式")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.recalculateAllLocked()
	var summary ReconciliationSummary
	summary.Month = month
	for _, order := range a.data.Orders {
		if order.Status != StatusSettled {
			continue
		}
		orderMonth := order.EndDate[:7]
		if orderMonth != month {
			continue
		}
		summary.Orders = append(summary.Orders, order)
		summary.TotalReceivable += order.PayableAmount
		if order.PaymentStatus == PaymentConfirmed {
			summary.TotalReceived += order.ReceivedAmount
			summary.ConfirmedCount++
			diff := order.ReceivedAmount - order.PayableAmount
			if diff < 0 {
				summary.ShortageCount++
			}
		} else {
			summary.UnconfirmedCount++
		}
	}
	summary.TotalReceivable = round(summary.TotalReceivable)
	summary.TotalReceived = round(summary.TotalReceived)
	summary.OutstandingBalance = round(summary.TotalReceivable - summary.TotalReceived)
	sort.Slice(summary.Orders, func(i, j int) bool { return summary.Orders[i].ID > summary.Orders[j].ID })
	writeJSON(w, summary)
}

func (a *App) handleCorrections(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		a.mu.Lock()
		defer a.mu.Unlock()
		writeJSON(w, a.data.CorrectionRequests)
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "只支持 POST 或 GET")
		return
	}
	var req CorrectionRequestReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	index := a.findOrderIndexLocked(req.OrderID)
	if index < 0 {
		writeError(w, http.StatusBadRequest, "订单不存在")
		return
	}
	order := &a.data.Orders[index]
	if order.PaymentStatus != PaymentConfirmed {
		writeError(w, http.StatusBadRequest, "只有已确认收款的订单可以申请修正")
		return
	}
	if req.NewReceived < 0 {
		writeError(w, http.StatusBadRequest, "新实收金额不能为负数")
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		writeError(w, http.StatusBadRequest, "请填写修正原因")
		return
	}
	now := time.Now().Format(time.RFC3339)
	correction := CorrectionRequest{
		ID:               fmt.Sprintf("CORR-%04d", a.data.NextCorrectionID),
		OrderID:          req.OrderID,
		OriginalReceived: order.ReceivedAmount,
		NewReceived:      round(req.NewReceived),
		Reason:           strings.TrimSpace(req.Reason),
		Status:           "pending",
		CreatedAt:        now,
	}
	a.data.CorrectionRequests = append(a.data.CorrectionRequests, correction)
	a.data.NextCorrectionID++
	order.Events = append(order.Events, Event{
		At:     now,
		Action: "提交修正申请",
		Note:   fmt.Sprintf("原实收 %s，申请修正为 %s，原因：%s", formatMoney(order.ReceivedAmount), formatMoney(req.NewReceived), req.Reason),
	})
	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存失败")
		return
	}
	writeJSON(w, correction)
}

func (a *App) handleCorrectionAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/corrections/"), "/")
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "修正申请操作不存在")
		return
	}
	id, action := parts[0], parts[1]
	a.mu.Lock()
	defer a.mu.Unlock()
	corrIndex := -1
	for i, corr := range a.data.CorrectionRequests {
		if corr.ID == id {
			corrIndex = i
			break
		}
	}
	if corrIndex < 0 {
		writeError(w, http.StatusNotFound, "修正申请不存在")
		return
	}
	correction := &a.data.CorrectionRequests[corrIndex]
	if correction.Status != "pending" {
		writeError(w, http.StatusBadRequest, "该申请已处理，不能重复审批")
		return
	}
	if action != "approve" && action != "reject" {
		writeError(w, http.StatusNotFound, "操作不存在")
		return
	}
	var req ApproveCorrectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	orderIndex := a.findOrderIndexLocked(correction.OrderID)
	if orderIndex < 0 {
		writeError(w, http.StatusBadRequest, "关联订单不存在")
		return
	}
	order := &a.data.Orders[orderIndex]
	now := time.Now().Format(time.RFC3339)
	if action == "approve" && req.Approved {
		correction.Status = "approved"
		correction.ApprovedAt = now
		oldDiff := round(order.ReceivedAmount - order.PayableAmount)
		order.ReceivedAmount = correction.NewReceived
		newDiff := round(order.ReceivedAmount - order.PayableAmount)
		order.Events = append(order.Events, Event{
			At:     now,
			Action: "修正申请已通过",
			Note:   fmt.Sprintf("实收从 %s 修正为 %s，差额从 %s 变为 %s，备注：%s", formatMoney(correction.OriginalReceived), formatMoney(correction.NewReceived), formatMoney(oldDiff), formatMoney(newDiff), req.Note),
		})
		recordIndex := -1
		for i, r := range a.data.PaymentRecords {
			if r.OrderID == correction.OrderID {
				recordIndex = i
				break
			}
		}
		if recordIndex >= 0 {
			a.data.PaymentRecords[recordIndex].ReceivedAmount = correction.NewReceived
			a.data.PaymentRecords[recordIndex].Difference = newDiff
			a.data.PaymentRecords[recordIndex].Remark += fmt.Sprintf("；修正：%s", req.Note)
		}
	} else {
		correction.Status = "rejected"
		correction.ApprovedAt = now
		order.Events = append(order.Events, Event{
			At:     now,
			Action: "修正申请已驳回",
			Note:   fmt.Sprintf("原因：%s", req.Note),
		})
	}
	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存失败")
		return
	}
	writeJSON(w, correction)
}

func formatMoney(v float64) string {
	return fmt.Sprintf("%.2f", v)
}

var _ = parseAmount
