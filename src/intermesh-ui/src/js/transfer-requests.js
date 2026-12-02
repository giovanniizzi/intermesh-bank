const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const OUTCOMES = new Set(['UNRESOLVED', 'PENDING', 'APPROVED', 'FAILED', 'REJECTED']);
export const REJECTION_MESSAGES = Object.freeze({
    DUPLICATE_APPROVAL_REQUIRED: 'An identical transfer is already pending. A separate duplicate requires explicit confirmation.',
    DUPLICATE_APPROVAL_NOT_ELIGIBLE: 'Duplicate approval is not available for this transfer. Check pending transfers before starting another request.',
    DUPLICATE_EXCEPTION_USED: 'Duplicate approval has already been used for these pending transfers, even if the approved duplicate has finished.',
    ACTIVE_CYCLE_BLOCKED: 'Another identical transfer is still pending. Check its status before starting another.',
    ACTIVE_CYCLE_CONFLICT: 'This request conflicts with another pending transfer. Check its status before trying again.',
    INSUFFICIENT_FUNDS: 'The transfer was rejected because available funds were insufficient.',
    DESTINATION_UNAVAILABLE: 'The recipient account is unavailable.',
    BENEFICIARY_NO_MATCH: 'The beneficiary name does not match.',
    SELF_TRANSFER_NOT_ALLOWED: 'Choose a different recipient account.'
});
const ERROR_MESSAGES = Object.freeze({
    REQUEST_INTENT_CONFLICT: 'This transfer reference is associated with different details. Keep the original request and check its status.',
    TRANSFER_REQUEST_NOT_FOUND: 'This transfer could not be found or accessed. An earlier request may still complete; keep the saved request.',
    COMMIT_OUTCOME_UNKNOWN: 'The transfer outcome is unknown. Check the status of this saved request.',
    TRANSFER_PERSISTENCE_UNAVAILABLE: 'The transfer service is unavailable. The financial outcome is not confirmed.'
});

export function normalizeBeneficiary(value) {
    if (typeof value !== 'string' || /[\u0000-\u001f\u007f-\u009f\u2028\u2029]/.test(value)) throw new Error('Enter a single-line beneficiary name.');
    const normalized = normalizeDescription(value.replace(/\p{White_Space}+/gu, ' '));
    if (!normalized || [...normalized].length > 100) throw new Error('Enter a beneficiary name of up to 100 characters.');
    return normalized;
}

export function userScope(claims) {
    if (!claims || !['iss', 'sub'].every(key => typeof claims[key] === 'string' && claims[key].trim())) {
        throw new Error('An authenticated user is required.');
    }
    return JSON.stringify([claims.iss, claims.sub]);
}

// Keep decimal digits intact; Number/parseFloat would round some valid amounts.
export function exactAmount(raw) {
    if (typeof raw !== 'string' || raw.length > 256) throw new Error('Enter a positive amount with at most two decimal places.');
    const match = /^(0|[1-9][0-9]*)(?:\.([0-9]+))?(?:[eE]([+-]?[0-9]+))?$/.exec(raw);
    if (!match) throw new Error('Enter a positive numeric amount.');
    const exponent = Number(match[3] || '0');
    if (!Number.isInteger(exponent) || Math.abs(exponent) > 1024) throw new Error('Amount exponent is out of range.');
    let cents = (match[1] + (match[2] || '')).replace(/^0+/, '') || '0';
    const shift = exponent - (match[2] || '').length + 2;
    if (shift >= 0) {
        cents += '0'.repeat(shift);
    } else {
        const end = cents.length + shift;
        if (end <= 0 || /[1-9]/.test(cents.slice(end))) throw new Error('Amount must have at most two decimal places.');
        cents = cents.slice(0, end);
    }
    cents = cents.replace(/^0+/, '') || '0';
    if (cents === '0' || cents.length > 15 || (cents.length === 15 && cents > '999999999999999')) {
        throw new Error('Amount must be positive and no greater than 9999999999999.99.');
    }
    cents = cents.padStart(3, '0');
    return cents.slice(0, -2) + '.' + cents.slice(-2);
}

// Unicode White_Space, code-point length and control rules match Java and Go.
export function normalizeDescription(value) {
    if (value == null) return '';
    if (typeof value !== 'string' || /[\u0000-\u001f\u007f-\u009f]/.test(value)) {
        throw new Error('Enter a single-line description of up to 140 characters.');
    }
    for (const character of value) {
        const code = character.codePointAt(0);
        if (code >= 0xD800 && code <= 0xDFFF) throw new Error('Description contains invalid text.');
    }
    const normalized = value.replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '');
    if (/[\u2028\u2029]/.test(normalized)) throw new Error('Enter a single-line description of up to 140 characters.');
    if ([...normalized].length > 140) throw new Error('Description must contain no more than 140 characters.');
    return normalized;
}

function accountText(value, maximum, source = false) {
    return typeof value === 'string' && value.trim() !== '' && [...value].length <= maximum
        && !/[\u0000-\u001f\u007f-\u009f]/.test(value) && (!source || !/\s/.test(value));
}

function validTransactionId(value) {
    return accountText(value, 50, true);
}

export function transferBody(intent) {
    if (exactAmount(intent.amount) !== intent.amount) throw new Error('Invalid saved amount.');
    const fields = JSON.stringify({
        transfer_request_id: intent.transfer_request_id,
        source_account: intent.source_account,
        target_account: intent.target_account,
        beneficiary_name: intent.beneficiary_name,
        description: intent.description,
        allowDuplicatePendingTransfer: intent.allowDuplicatePendingTransfer
    });
    return fields.slice(0, -1) + ',"amount":' + intent.amount + '}';
}

function resultFor(status, body, intent, recovery) {
    const unknown = { notice: 'UNCONFIRMED' };
    if (!recovery && status === 422 && body?.status === 'SETTLEMENT_REJECTED'
            && body.transaction_state === 'FAILED' && validTransactionId(body.transaction_id)) {
        return { outcome: 'FAILED', notice: '', transaction_id: body.transaction_id };
    }
    if (!body || typeof body !== 'object' || Array.isArray(body)) return unknown;
    if (!recovery && status === 200 && body.description === intent.description && body.ledgerTransferResponseDTO?.status === 'COMMITTED'
            && validTransactionId(body.ledgerTransferResponseDTO.transaction_id)) {
        return { outcome: 'APPROVED', notice: '', transaction_id: body.ledgerTransferResponseDTO.transaction_id };
    }
    if (body.beneficiary_name === intent.beneficiary_name && body.description === intent.description && body.transfer_request_id?.toLowerCase?.() === intent.transfer_request_id.toLowerCase()
            && typeof body.new_transaction_created === 'boolean'
            && typeof body.duplicate_pending_approved === 'boolean'
            && Number.isSafeInteger(body.matching_pending_count) && body.matching_pending_count >= 0) {
        const envelope = recovery ? status === 200 && body.status === 'RECOVERED' && !body.new_transaction_created
            : (body.status === 'REPLAYED' && !body.new_transaction_created)
                || (body.status === 'FROZEN' && body.new_transaction_created && body.transaction_state === 'PENDING');
        if (body.admission_status === 'ADMITTED' && status === 200 && envelope
                && ['PENDING', 'APPROVED', 'FAILED'].includes(body.transaction_state)
                && validTransactionId(body.transaction_id) && body.rejection_code == null
                && (recovery || body.duplicate_pending_approved === intent.allowDuplicatePendingTransfer)) {
            return { outcome: body.transaction_state, notice: '', transaction_id: body.transaction_id };
        }
        const rejectionStatus = recovery ? envelope
            : body.status === 'REJECTED' && status === (['INSUFFICIENT_FUNDS','DESTINATION_UNAVAILABLE','BENEFICIARY_NO_MATCH','SELF_TRANSFER_NOT_ALLOWED'].includes(body.rejection_code) ? 422 : 409);
        if (body.admission_status === 'REJECTED' && rejectionStatus && !body.new_transaction_created
                && !body.duplicate_pending_approved && body.transaction_id === null && body.transaction_state === null
                && Object.hasOwn(REJECTION_MESSAGES, body.rejection_code)) {
            return { outcome: 'REJECTED', notice: '', rejection_code: body.rejection_code, transaction_id: null };
        }
    }
    if (Object.hasOwn(ERROR_MESSAGES, body.code)) {
        const expected = { REQUEST_INTENT_CONFLICT: 409, TRANSFER_REQUEST_NOT_FOUND: 404,
            COMMIT_OUTCOME_UNKNOWN: 503, TRANSFER_PERSISTENCE_UNAVAILABLE: 503 };
        if (status === expected[body.code]) return { notice: body.code };
    }
    if (recovery && status === 404) return { notice: 'TRANSFER_REQUEST_NOT_FOUND' };
    if (status === 401 || status === 403) return { notice: 'AUTH_REQUIRED' };
    // Orchestrator's top-level FAILED describes workflow failure, not persisted financial state.
    return unknown;
}

export function describeIntent(intent) {
    const outcome = {
        UNRESOLVED: 'Financial outcome is not confirmed. Check status before replacing this request.',
        PENDING: 'Transfer is PENDING. This transfer is not completed.',
        APPROVED: 'Reported status: APPROVED.',
        FAILED: 'Reported status: FAILED.',
        REJECTED: 'Transfer request rejected; no financial transaction was created for this request. '
            + (REJECTION_MESSAGES[intent.rejection_code] || '')
    }[intent.outcome];
    const notice = ERROR_MESSAGES[intent.notice] || ({
        UNCONFIRMED: 'The latest response could not be confirmed. Keep this saved request and check its status.',
        AUTH_REQUIRED: 'Sign in again as the original account holder to check this transfer.',
        STORAGE_ERROR: 'The latest result could not be saved. Keep this tab open and check status.'
    }[intent.notice] || '');
    return outcome + (notice ? ' ' + notice : '');
}

export class TransferRequests {
    constructor({ storage, crypto, fetch, getClaims, getToken, onChange = () => {} }) {
        this.storage = storage;
        this.crypto = crypto;
        this.fetch = fetch;
        this.getClaims = getClaims;
        this.getToken = getToken;
        this.onChange = onChange;
        this.scope = userScope(getClaims());
        this.key = 'intermesh.transfer-intents.v1:' + this.scope;
        this.busy = false;
        this.detached = false;
        this.storageFailed = false;
        this.data = { version: 1, activeId: null, intents: [] };
        const saved = storage.getItem(this.key);
        if (saved !== null) {
            const data = JSON.parse(saved);
            if (data?.version !== 1 || !Array.isArray(data.intents)
                    || !(data.activeId === null || typeof data.activeId === 'string')) throw new Error('Saved transfer information is unreadable. Keep this tab open for recovery.');
            const ids = new Set();
            for (const intent of data.intents) {
                if (!this.validSavedIntent(intent) || ids.has(intent.transfer_request_id)) throw new Error('Saved transfer information is unreadable. Keep this tab open for recovery.');
                ids.add(intent.transfer_request_id);
            }
            if (data.activeId !== null && !ids.has(data.activeId)) throw new Error('Saved transfer selection is invalid.');
            this.data = data;
        }
    }

    validSavedIntent(intent) {
        try {
            const fields = ['transfer_request_id', 'source_account', 'target_account', 'amount', 'description', 'beneficiary_name',
                'allowDuplicatePendingTransfer', 'outcome', 'notice', 'transaction_id', 'rejection_code',
                'created_at', 'confirmation_request_id'];
            return intent && Object.keys(intent).every(key => fields.includes(key)) && UUID.test(intent.transfer_request_id)
                && accountText(intent.source_account, 50, true) && accountText(intent.target_account, 34)
                && typeof intent.allowDuplicatePendingTransfer === 'boolean' && exactAmount(intent.amount) === intent.amount
                && typeof intent.description === 'string' && normalizeDescription(intent.description) === intent.description
                && normalizeBeneficiary(intent.beneficiary_name) === intent.beneficiary_name
                && OUTCOMES.has(intent.outcome) && typeof intent.notice === 'string'
                && (intent.transaction_id === null || validTransactionId(intent.transaction_id))
                && (intent.rejection_code === null || Object.hasOwn(REJECTION_MESSAGES, intent.rejection_code))
                && (intent.outcome !== 'REJECTED' || Object.hasOwn(REJECTION_MESSAGES, intent.rejection_code))
                && typeof intent.created_at === 'string' && !Number.isNaN(Date.parse(intent.created_at))
                && (intent.confirmation_request_id === null || UUID.test(intent.confirmation_request_id));
        } catch { return false; }
    }

    isCurrent() {
        try { return !this.detached && this.scope === userScope(this.getClaims()); } catch { return false; }
    }
    assertCurrent() {
        if (!this.isCurrent()) throw new Error('User changed. Sign in as the original user to recover this request.');
    }
    notify() { if (this.isCurrent()) this.onChange(); }
    get active() {
        const intent = this.data.intents.find(item => item.transfer_request_id === this.data.activeId);
        return intent ? { ...intent } : null;
    }
    get intents() { return this.data.intents.map(intent => ({ ...intent })); }
    detach() { this.detached = true; }
    save() {
        this.assertCurrent();
        try { this.storage.setItem(this.key, JSON.stringify(this.data)); }
        catch { this.storageFailed = true; throw new Error('Transfer information could not be saved. No further payments will be submitted from this page.'); }
    }
    select(id) {
        this.assertCurrent();
        if (this.busy) return;
        if (id !== null && !this.data.intents.some(intent => intent.transfer_request_id === id)) throw new Error('Unknown transfer request.');
        this.data.activeId = id;
        this.save();
        this.notify();
    }
    startNew() { this.select(null); }

    create(values, approval = false) {
        this.assertCurrent();
        if (this.busy || this.active || this.storageFailed) throw new Error('Finish selecting the existing intent before creating another.');
        const intent = this.newIntent(values, approval);
        this.data.intents.push(intent);
        this.data.activeId = intent.transfer_request_id;
        this.save(); // Persist before any financial POST.
        this.notify();
        return { ...intent };
    }

    newIntent(values, approval) {
        if (!accountText(values.source_account, 50, true) || !accountText(values.target_account, 34)
                || typeof approval !== 'boolean') throw new Error('Enter a valid source account and destination.');
        const amount = exactAmount(values.amount);
        const description = normalizeDescription(values.description);
        const beneficiary_name = normalizeBeneficiary(values.beneficiary_name);
        if (typeof this.crypto?.randomUUID !== 'function') throw new Error('Creating a secure transfer reference requires a supported browser and HTTPS.');
        const id = this.crypto.randomUUID();
        if (!UUID.test(id) || this.data.intents.some(intent => intent.transfer_request_id === id)) throw new Error('Could not create a unique transfer reference.');
        return { transfer_request_id: id, source_account: values.source_account,
            target_account: values.target_account, amount, description, beneficiary_name, allowDuplicatePendingTransfer: approval,
            outcome: 'UNRESOLVED', notice: '', transaction_id: null, rejection_code: null,
            created_at: new Date().toISOString(), confirmation_request_id: null };
    }

    approveDuplicate(id) {
        this.assertCurrent();
        if (this.busy || this.storageFailed) throw new Error('A request is in progress or cannot be saved.');
        const original = this.data.intents.find(intent => intent.transfer_request_id === id);
        if (!original || original.outcome !== 'REJECTED' || original.rejection_code !== 'DUPLICATE_APPROVAL_REQUIRED'
                || original.allowDuplicatePendingTransfer) throw new Error('This request cannot authorize a duplicate.');
        if (original.confirmation_request_id) {
            this.select(original.confirmation_request_id);
            return { ...this.active };
        }
        const approved = this.newIntent(original, true);
        this.data.intents.push(approved);
        this.data.activeId = approved.transfer_request_id;
        original.confirmation_request_id = approved.transfer_request_id;
        this.save(); // Persist the rejected UUID, new intent and their link in one write.
        this.notify();
        return { ...approved };
    }

    async send(id) { return this.request(id, false); }
    async recover(id) { return this.request(id, true); }
    async request(id, recovery) {
        this.assertCurrent();
        if (this.busy) return false;
        const intent = this.data.intents.find(item => item.transfer_request_id === id);
        if (!intent) throw new Error('Unknown transfer request.');
        if (!recovery && (this.storageFailed || ['APPROVED', 'FAILED', 'REJECTED'].includes(intent.outcome))) {
            throw new Error('Check the status of this saved request. Start a new transfer only if you intend to request another payment.');
        }
        this.busy = true;
        this.notify();
        try {
            if (!recovery) this.save();
            const token = await this.getToken();
            this.assertCurrent();
            if (typeof token !== 'string' || !token) throw new Error('Authentication required.');
            const options = { method: recovery ? 'GET' : 'POST', cache: 'no-store', redirect: 'error',
                headers: { Authorization: `Bearer ${token}` } };
            if (!recovery) {
                options.headers['Content-Type'] = 'application/json';
                options.body = transferBody(intent);
            }
            const response = await this.fetch('/api/v1/' + (recovery ? 'transfer-requests/' + encodeURIComponent(id) : 'transfers'), options);
            let body;
            try { body = await response.json(); } catch { body = null; }
            this.assertCurrent();
            const result = resultFor(response.status, body, intent, recovery);
            // A failed check does not erase a previously observed financial decision.
            Object.assign(intent, result);
            this.save();
            return true;
        } catch {
            if (this.isCurrent()) {
                intent.notice = this.storageFailed ? 'STORAGE_ERROR' : 'UNCONFIRMED';
                try { this.save(); } catch { /* Keep the original persisted intent for recovery. */ }
            }
            return false;
        } finally {
            this.busy = false;
            this.notify();
        }
    }
}
