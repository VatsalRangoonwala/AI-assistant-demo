package domain

import "time"

type Role string

const (
	RoleOwner   Role = "owner"
	RoleManager Role = "manager"
	RoleStaff   Role = "staff"
)

type UserContext struct {
	BusinessID string `json:"business_id"`
	UserID     string `json:"user_id"`
	UserName   string `json:"user_name"`
	Role       Role   `json:"role"`
}

type Business struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Customer struct {
	ID          string  `json:"id"`
	BusinessID  string  `json:"business_id"`
	Name        string  `json:"name"`
	Phone       string  `json:"phone"`
	Outstanding float64 `json:"outstanding"`
	Notes       string  `json:"notes"` // Used to test prompt-injection defense
}

type Product struct {
	ID                string  `json:"id"`
	BusinessID        string  `json:"business_id"`
	Name              string  `json:"name"`
	SKU               string  `json:"sku"`
	Quantity          int     `json:"quantity"`
	Price             float64 `json:"price"`
	LowStockThreshold int     `json:"low_stock_threshold"`
}

type Invoice struct {
	ID            string    `json:"id"`
	BusinessID    string    `json:"business_id"`
	InvoiceNumber string    `json:"invoice_number"`
	CustomerID    string    `json:"customer_id"`
	CustomerName  string    `json:"customer_name"`
	ProductName   string    `json:"product_name"`
	Quantity      int       `json:"quantity"`
	TotalAmount   float64   `json:"total_amount"`
	Status        string    `json:"status"` // ISSUED, PAID, OVERDUE
	CreatedAt     time.Time `json:"created_at"`
}

type PendingAction struct {
	ID          string         `json:"id"`
	BusinessID  string         `json:"business_id"`
	UserID      string         `json:"user_id"`
	ToolName    string         `json:"tool_name"`
	Summary     string         `json:"summary"`
	ArgsJSON    string         `json:"args_json"`
	PreviewData map[string]any `json:"preview_data"`
	ExpiresAt   time.Time      `json:"expires_at"`
}

type AuditLog struct {
	Timestamp  time.Time `json:"timestamp"`
	BusinessID string    `json:"business_id"`
	UserID     string    `json:"user_id"`
	Role       Role      `json:"role"`
	ToolName   string    `json:"tool_name"`
	Args       string    `json:"args"`
	Status     string    `json:"status"` // EXECUTED, DENIED_RBAC, PENDING_CONFIRM, REJECTED
	Detail     string    `json:"detail"`
}