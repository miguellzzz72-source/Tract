/**
 * Only connectors that exist in ../reconciliation. `raw` is an invented payload cut to the fields
 * the connector reads. Each one was run through the connector's own parser, and the records below
 * are what it returned: reference, description, sign and amount. Those records were then reconciled
 * against one entry of 89.90: the payment matched with 95 and the fee came back as
 * missing_in_ledger, high severity, for all five. If you change a payload, run it again.
 */
export type Provider = {
  name: string;
  reads: string;
  text: string;
  /** How this provider writes money, in one line. */
  terms: string;
  raw: string;
  reference: string;
  payment: string;
  fee: string;
};

export const PAYMENT = "89.90";
export const FEE = "−3.59";
export const SCORE = 95;

export const providers: Provider[] = [
  {
    name: "AbacatePay",
    reads: "Balance statement",
    text: "One record for each movement, so a payment and its fee stay separate. A webhook can also start a pull.",
    terms: "In cents, always positive. The direction is a separate field.",
    raw: `{
  "id": "tran_4473",
  "referenceId": "PED-4473",
  "movements": [
    { "amount": 8990,
      "balanceEffect": "credit" },
    { "amount": 359,
      "balanceEffect": "debit" }
  ]
}`,
    reference: "PED-4473",
    payment: "payment",
    fee: "fee",
  },
  {
    name: "Stripe",
    reads: "Balance transactions",
    text: "Gross and fee become two records, read in the currency of the source.",
    terms: "In the currency’s smallest unit, with the fee inside the payment.",
    raw: `{
  "id": "txn_4473",
  "source": "ch_4473",
  "type": "charge",
  "amount": 8990,
  "fee": 359,
  "currency": "brl"
}`,
    reference: "ch_4473",
    payment: "charge",
    fee: "charge · fee",
  },
  {
    name: "Mercado Pago",
    reads: "Settled payments",
    text: "Gross, the fees the seller absorbs and each refund, as separate records.",
    terms: "In decimals, with a list of fees and who pays each one.",
    raw: `{
  "id": 884473,
  "external_reference": "PED-4473",
  "transaction_amount": 89.90,
  "fee_details": [
    { "amount": 3.59,
      "fee_payer": "collector" }
  ]
}`,
    reference: "PED-4473",
    payment: "Mercado Pago",
    fee: "Mercado Pago · fee",
  },
  {
    name: "Pagar.me",
    reads: "Paid receivables, completed transfers",
    text: "Refunds and chargebacks keep their sign. Fees are booked on their own.",
    terms: "In cents, by receivable, with the fee inside it.",
    raw: `{
  "id": 554473,
  "charge_id": "ch_4473",
  "status": "paid",
  "type": "credit",
  "amount": 8990,
  "fee": 359
}`,
    reference: "ch_4473",
    payment: "payable · credit",
    fee: "payable · credit · fee",
  },
  {
    name: "Asaas",
    reads: "Financial transactions",
    text: "One signed record for each statement entry, including types Asaas adds later.",
    terms: "In decimals, already signed, one entry for each movement.",
    raw: `{ "id": "fin_4473",
  "paymentId": "pay_4473",
  "type": "PAYMENT_RECEIVED",
  "value": 89.90 }
{ "id": "fin_4474",
  "paymentId": "pay_4473",
  "type": "PAYMENT_FEE",
  "value": -3.59 }`,
    reference: "pay_4473",
    payment: "PAYMENT_RECEIVED",
    fee: "PAYMENT_FEE",
  },
];
