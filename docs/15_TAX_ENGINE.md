# 🧮 Invostar — Dynamic Multi-Tax Engine Specification

This document details the mathematical models, configuration schemas, and computation rules for the **Dynamic Multi-Tax Engine** in Invostar.

---

## 1. Engine Objective & Scope

Retailers and wholesalers operate under wildly varying tax jurisdictions. Invostar provides a **rule-driven dynamic tax calculator** capable of handling:
- **Standard Flat Taxes / VAT:** Single percentage applied across product categories (e.g. 5%, 15%, 20%).
- **Split / Dual Taxes (Indian GST / Canadian GST+PST):**
  - Intra-State Sale $\rightarrow$ Split equally into Central GST (CGST) and State GST (SGST).
  - Inter-State Sale $\rightarrow$ Consolidated Integrated GST (IGST).
- **Compound / Cascading Taxes:** Secondary tax calculated on top of the subtotal *plus* prior taxes.
- **Inclusive vs. Exclusive Pricing:** Seamless switching between price tags that already include tax (B2C retail standard) and price tags where tax is added on top at checkout (B2B wholesale standard).
- **Exemptions & Zero-Rated Goods:** Tax exemption certificates, non-taxable essentials, and export regimes.

---

## 2. Tax Computation Formulas

### 2.1 Tax-Exclusive Mode (B2B Default)
When prices are displayed exclusive of tax:

$$\text{Taxable Amount} = (\text{Unit Price} \times \text{Quantity}) - \text{Line Discount}$$

$$\text{Tax Amount}_i = \text{Taxable Amount} \times \frac{r_i}{100}$$

$$\text{Line Total} = \text{Taxable Amount} + \sum_{i} \text{Tax Amount}_i$$

where $r_i$ is the percentage rate of tax component $i$.

---

### 2.2 Tax-Inclusive Mode (B2C / POS Retail Default)
When the retail price tag includes tax:
Let $G$ be the Gross Line Price after line discounts, and $R_{\text{total}} = \sum r_i$ be the sum of all applicable tax percentage rates.

$$\text{Base Taxable Amount} = \frac{G}{1 + \frac{R_{\text{total}}}{100}}$$

$$\text{Total Tax} = G - \text{Base Taxable Amount}$$

For each component $i$ in a split tax group:
$$\text{Tax Component}_i = \text{Base Taxable Amount} \times \frac{r_i}{100}$$

*Example:* A customer buys a jacket priced at \$110.00 inclusive of a 10% VAT.
$$\text{Base Taxable Amount} = \frac{110.00}{1 + 0.10} = \frac{110.00}{1.10} = \$100.00$$
$$\text{Tax Amount} = \$110.00 - \$100.00 = \$10.00$$

---

### 2.3 Compound / Cascading Tax Mode
In jurisdictions where Tax B applies to the total of Subtotal + Tax A:

$$\text{Tax}_A = \text{Subtotal} \times \frac{r_A}{100}$$

$$\text{Tax}_B = (\text{Subtotal} + \text{Tax}_A) \times \frac{r_B}{100}$$

$$\text{Total Tax} = \text{Tax}_A + \text{Tax}_B$$

---

## 3. Tax Data Schema

```mermaid
erDiagram
    TAX_CATEGORIES ||--o{ TAX_RATES : contains
    TAX_GROUPS ||--o{ TAX_GROUP_ITEMS : bundles
    TAX_RATES ||--o{ TAX_GROUP_ITEMS : members
    TAX_RULES ||--o{ TAX_GROUPS : resolves_to
```

```sql
-- High-level categories (e.g. Standard 18%, Reduced 5%, Zero-Rated, Exempt)
CREATE TABLE tax_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    code VARCHAR(50) NOT NULL,
    description TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    UNIQUE(organization_id, code)
);

-- Individual rates (e.g. CGST 9%, SGST 9%, IGST 18%, VAT 15%)
CREATE TABLE tax_rates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    tax_category_id UUID NOT NULL REFERENCES tax_categories(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    code VARCHAR(50) NOT NULL,
    rate NUMERIC(7, 4) NOT NULL, -- e.g. 9.0000 for 9%
    is_compound BOOLEAN NOT NULL DEFAULT FALSE,
    compound_priority INT NOT NULL DEFAULT 0,
    ledger_account_id UUID REFERENCES accounts(id), -- Tax payable account
    UNIQUE(organization_id, code)
);

-- Bundles multiple rates together (e.g. "GST 18% Intra-State" bundles CGST 9% + SGST 9%)
CREATE TABLE tax_groups (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    code VARCHAR(50) NOT NULL,
    is_inclusive_default BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE(organization_id, code)
);

CREATE TABLE tax_group_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tax_group_id UUID NOT NULL REFERENCES tax_groups(id) ON DELETE CASCADE,
    tax_rate_id UUID NOT NULL REFERENCES tax_rates(id) ON DELETE RESTRICT,
    sequence_order INT NOT NULL DEFAULT 1
);
```

---

## 4. Jurisdiction Resolution Rule Engine

When an item is added to a POS cart or B2B invoice:
1. Identify product's assigned `tax_category_id`.
2. Inspect customer's tax status:
   - If customer is marked `tax_exempt`, apply `0.00%` and record exemption certificate ID.
3. Inspect origin location (store/warehouse branch) vs. destination location (customer shipping address):
   - **Intra-Region:** If Origin State/Province == Destination State/Province, resolve to Intra-State Tax Group (e.g. CGST + SGST).
   - **Inter-Region:** If Origin State/Province != Destination State/Province, resolve to Inter-State Tax Group (e.g. IGST).
   - **Export:** If Destination Country != Origin Country, resolve to Zero-Rated Export Group.
4. Compute base amount and individual tax components according to item pricing mode (`inclusive` vs `exclusive`).

---

## 5. Rounding Standards & Ledger Postings

### 5.1 Rounding Precision
- Calculations are maintained at 4 decimal places during line item multiplication.
- Final tax amounts are rounded to **2 decimal places** using the **Half-Up (Banker's or Standard Arithmetic)** rounding mode.
- In split tax groups, if half-cent rounding creates a 1-cent discrepancy between the total tax and sum of split components, the discrepancy is attributed to the primary central tax component to ensure exact debit/credit ledger balance.

### 5.2 Automated Accounting Journal Mapping
Every tax transaction automatically posts to the designated tax liability or tax credit accounts:
- **POS Sale / Sales Invoice (Output Tax):**
  - `Credit: Tax Payable Account (e.g. 2100 - Output VAT / CGST / SGST Payable)`
- **Purchase Order / Vendor GRN (Input Tax Credit):**
  - `Debit: Tax Input Credit Account (e.g. 1300 - Input VAT / CGST / SGST Receivable)`

