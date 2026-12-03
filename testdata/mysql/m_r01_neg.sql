SET SESSION lock_wait_timeout = 5;
CREATE INDEX idx_orders_customer ON orders (customer_id);
