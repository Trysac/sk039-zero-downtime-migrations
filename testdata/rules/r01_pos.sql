SET lock_timeout = '5s';
CREATE INDEX idx_orders_customer ON orders (customer_id);
