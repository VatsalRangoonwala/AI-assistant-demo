package ai

import (
	"encoding/json"
	"fmt"
	"time"

	"aibos-phase6-demo/internal/domain"
	"aibos-phase6-demo/internal/service"
)

// AllowedTools filters tool definitions by user role before sending schemas to the LLM.
func AllowedTools(role domain.Role) []ToolDefinition {
	all := map[string]ToolDefinition{
		"search_customers": {
			Type: "function",
			Function: FunctionSchema{
				Name:        "search_customers",
				Description: "Search customers in the current business by name or phone number.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query": map[string]any{"type": "string", "description": "Customer name or phone substring (empty returns all)"},
					},
					"required": []string{"query"},
				},
			},
		},
		"search_products": {
			Type: "function",
			Function: FunctionSchema{
				Name:        "search_products",
				Description: "Search products in the current business by product name or SKU.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query": map[string]any{"type": "string", "description": "Product name or SKU substring (empty returns all)"},
					},
					"required": []string{"query"},
				},
			},
		},
		"get_low_stock_products": {
			Type: "function",
			Function: FunctionSchema{
				Name:        "get_low_stock_products",
				Description: "List all products whose available quantity is at or below their low-stock threshold.",
				Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
			},
		},
		"get_unpaid_invoices": {
			Type: "function",
			Function: FunctionSchema{
				Name:        "get_unpaid_invoices",
				Description: "List all ISSUED or OVERDUE unpaid invoices for the current business.",
				Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
			},
		},
		"get_sales_summary": {
			Type: "function",
			Function: FunctionSchema{
				Name:        "get_sales_summary",
				Description: "Get total invoice count, total sales revenue in INR, and total unpaid dues.",
				Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
			},
		},
		"add_inventory": {
			Type: "function",
			Function: FunctionSchema{
				Name:        "add_inventory",
				Description: "Add stock quantity to an existing product. Requires user confirmation before committing.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"product_id": map[string]any{"type": "string", "description": "Exact product ID (e.g., prod_2)"},
						"quantity":   map[string]any{"type": "integer", "description": "Positive number of units to add"},
					},
					"required": []string{"product_id", "quantity"},
				},
			},
		},
		"create_invoice": {
			Type: "function",
			Function: FunctionSchema{
				Name:        "create_invoice",
				Description: "Draft and create an invoice for a customer and product, deducting stock. Requires user confirmation.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"customer_id": map[string]any{"type": "string", "description": "Exact customer ID from search_customers"},
						"product_id":  map[string]any{"type": "string", "description": "Exact product ID from search_products"},
						"quantity":    map[string]any{"type": "integer", "description": "Number of units to bill"},
					},
					"required": []string{"customer_id", "product_id", "quantity"},
				},
			},
		},
	}

	// RBAC allowlist per role
	roleMap := map[domain.Role][]string{
		domain.RoleStaff:   {"search_customers", "search_products", "get_low_stock_products", "create_invoice"},
		domain.RoleManager: {"search_customers", "search_products", "get_low_stock_products", "get_unpaid_invoices", "add_inventory", "create_invoice"},
		domain.RoleOwner:   {"search_customers", "search_products", "get_low_stock_products", "get_unpaid_invoices", "get_sales_summary", "add_inventory", "create_invoice"},
	}

	var defs []ToolDefinition
	for _, name := range roleMap[role] {
		if def, ok := all[name]; ok {
			defs = append(defs, def)
		}
	}
	return defs
}

func isRoleAllowed(role domain.Role, toolName string) bool {
	for _, t := range AllowedTools(role) {
		if t.Function.Name == toolName {
			return true
		}
	}
	return false
}

// ExecuteConfirmedAction runs a previously staged mutating tool after user approval.
func ExecuteConfirmedAction(store *service.Store, user domain.UserContext, action domain.PendingAction) (string, error) {
	if !isRoleAllowed(user.Role, action.ToolName) {
		return "", fmt.Errorf("role %s is not permitted to execute %s", user.Role, action.ToolName)
	}

	switch action.ToolName {
	case "add_inventory":
		var args struct {
			ProductID string `json:"product_id"`
			Quantity  int    `json:"quantity"`
		}
		if err := json.Unmarshal([]byte(action.ArgsJSON), &args); err != nil {
			return "", err
		}
		updated, err := store.AddInventory(user.BusinessID, args.ProductID, args.Quantity)
		if err != nil {
			return "", err
		}
		store.AddAudit(domain.AuditLog{
			Timestamp: time.Now(), BusinessID: user.BusinessID, UserID: user.UserID, Role: user.Role,
			ToolName: action.ToolName, Args: action.ArgsJSON, Status: "EXECUTED",
			Detail: fmt.Sprintf("Added %d units to %s (new stock: %d)", args.Quantity, updated.Name, updated.Quantity),
		})
		return fmt.Sprintf("Confirmed! Added %d units to **%s** (%s). Updated stock: **%d units**.", args.Quantity, updated.Name, updated.SKU, updated.Quantity), nil

	case "create_invoice":
		var args struct {
			CustomerID string `json:"customer_id"`
			ProductID  string `json:"product_id"`
			Quantity   int    `json:"quantity"`
		}
		if err := json.Unmarshal([]byte(action.ArgsJSON), &args); err != nil {
			return "", err
		}
		inv, err := store.CreateInvoice(user.BusinessID, args.CustomerID, args.ProductID, args.Quantity)
		if err != nil {
			return "", err
		}
		store.AddAudit(domain.AuditLog{
			Timestamp: time.Now(), BusinessID: user.BusinessID, UserID: user.UserID, Role: user.Role,
			ToolName: action.ToolName, Args: action.ArgsJSON, Status: "EXECUTED",
			Detail: fmt.Sprintf("Created %s for %s (₹%.2f)", inv.InvoiceNumber, inv.CustomerName, inv.TotalAmount),
		})
		return fmt.Sprintf("Confirmed! Invoice **%s** created for **%s** (%d × %s) totaling **₹%.2f**. Stock updated.", inv.InvoiceNumber, inv.CustomerName, inv.Quantity, inv.ProductName, inv.TotalAmount), nil

	default:
		return "", fmt.Errorf("unsupported confirmed tool: %s", action.ToolName)
	}
}