-- Cart orders may contain multiple tickets, so ticket_id is represented by invoice_items.
ALTER TABLE invoices ALTER COLUMN ticket_id DROP NOT NULL;
