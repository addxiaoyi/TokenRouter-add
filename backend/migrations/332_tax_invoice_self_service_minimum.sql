-- 332_tax_invoice_self_service_minimum.sql adds the opt-in deployment policy
-- for customer invoice requests and enforces the actual CNY payment minimum.
-- Migration 319 remains unchanged because deployed databases verify its checksum.
--
-- The application sets this transaction-local policy only after checking the
-- configured service policy and the latest order facts under the payment lock.
-- Approved orders retain their individual finance evidence in the snapshot.
ALTER TABLE payment_tax_invoices
    ADD COLUMN IF NOT EXISTS platform_trade_no VARCHAR(128) NOT NULL DEFAULT '';

CREATE OR REPLACE FUNCTION guard_payment_tax_invoice() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    payment payment_orders%ROWTYPE;
    approval payment_tax_invoice_eligibility%ROWTYPE;
BEGIN
    IF TG_OP='INSERT' THEN
        SELECT * INTO payment FROM payment_orders WHERE id=NEW.order_id FOR UPDATE;
        IF NOT FOUND OR payment.user_id<>NEW.user_id OR payment.status<>'COMPLETED'
           OR payment.paid_at IS NULL OR payment.refund_amount<>0
           OR payment.refund_at IS NOT NULL OR payment.refund_requested_at IS NOT NULL
           OR payment.pay_amount*100<=1000 THEN
            RAISE EXCEPTION 'payment is not eligible for a tax invoice' USING ERRCODE='23514';
        END IF;
        IF COALESCE(NULLIF(NEW.platform_trade_no,''),NEW.trade_no)<>payment.payment_trade_no
           OR payment.pay_amount*100<>NEW.amount_cents
           OR NOT (
                (payment.payment_type ~ '^(wxpay|alipay)($|_)' AND COALESCE(payment.provider_key,'')='easypay'
                 AND NEW.trade_no=payment.payment_trade_no AND NEW.trade_no ~ '^[a-f0-9]{32}$')
                OR
                (payment.payment_type='starpay' AND COALESCE(payment.provider_key,'')='starpay'
                 AND NEW.platform_trade_no<>NEW.trade_no AND NEW.trade_no ~ '^[a-f0-9]{32}$')
           )
           OR COALESCE(payment.provider_instance_id,'')<>NEW.provider_instance_id
           OR COALESCE(payment.provider_snapshot->>'provider_instance_id','')<>NEW.provider_instance_id
           OR COALESCE(payment.provider_snapshot->>'provider_key','')<>payment.provider_key
           OR COALESCE(payment.provider_snapshot->>'currency','')<>'CNY'
           OR COALESCE(payment.provider_snapshot->>'merchant_id','')<>NEW.epay_pid THEN
            RAISE EXCEPTION 'payment identity differs from tax invoice snapshot' USING ERRCODE='23514';
        END IF;
        SELECT * INTO approval FROM payment_tax_invoice_eligibility
            WHERE order_id=NEW.order_id AND revoked_at IS NULL FOR SHARE;
        IF NOT FOUND AND COALESCE(current_setting('tokenrouter.tax_invoice_self_service',true),'false')<>'true' THEN
            RAISE EXCEPTION 'financial approval is required for tax invoice' USING ERRCODE='23514';
        END IF;
        IF NEW.status<>'UNKNOWN' OR NEW.remote_id<>'' OR NEW.invoice_no<>'' THEN
            RAISE EXCEPTION 'new tax invoice must preserve an unknown outcome' USING ERRCODE='23514';
        END IF;
        IF FOUND THEN
            NEW.approval_snapshot=jsonb_build_object('reference',approval.reference,
                'approved_by',approval.approved_by,'approved_at',approval.approved_at);
        ELSE
            NEW.approval_snapshot=jsonb_build_object('policy','self_service');
        END IF;
        RETURN NEW;
    END IF;
    IF ROW(NEW.id,NEW.order_id,NEW.user_id,NEW.request_id,NEW.trade_no,NEW.platform_trade_no,NEW.amount_cents,
           NEW.buyer_type,NEW.title,NEW.tax_id,NEW.email,NEW.endpoint,NEW.merchant_id,
           NEW.epay_pid,NEW.provider_instance_id,NEW.approval_snapshot)
       IS DISTINCT FROM
       ROW(OLD.id,OLD.order_id,OLD.user_id,OLD.request_id,OLD.trade_no,OLD.platform_trade_no,OLD.amount_cents,
           OLD.buyer_type,OLD.title,OLD.tax_id,OLD.email,OLD.endpoint,OLD.merchant_id,
           OLD.epay_pid,OLD.provider_instance_id,OLD.approval_snapshot) THEN
        RAISE EXCEPTION 'tax invoice application is immutable' USING ERRCODE='23514';
    END IF;
    IF (OLD.remote_id<>'' AND NEW.remote_id<>OLD.remote_id)
       OR (OLD.invoice_no<>'' AND NEW.invoice_no<>OLD.invoice_no) THEN
        RAISE EXCEPTION 'tax invoice remote identity is immutable' USING ERRCODE='23514';
    END IF;
    IF (OLD.status IN ('FAILED','REVERSED') AND NEW.status<>OLD.status)
       OR (OLD.status='ISSUED' AND NEW.status NOT IN ('ISSUED','REVERSING','REVERSED'))
       OR (OLD.status='REVERSING' AND NEW.status NOT IN ('REVERSING','ISSUED','REVERSED')) THEN
        RAISE EXCEPTION 'tax invoice observation cannot regress' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END;
$$;
