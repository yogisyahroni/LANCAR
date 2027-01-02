import { Request, Response } from 'express';
import { db } from '../../db';
import { securityLog } from '../../security/logRedaction';

const NAME_PATTERN = /^[a-zA-Z0-9\s.\-]+$/;

const badRequest = (res: Response, message: string) =>
  res.status(400).json({ status: 'error', code: 'ERR_BAD_REQUEST', message });

// Customer web sessions are HttpOnly cookies; auth-service only accepts Bearer
// JWTs, so this route lives beside the other cookie-or-JWT customer profile
// endpoints in admin-service and writes the same users columns.
export const updateCustomerBankProfile = async (req: Request, res: Response): Promise<void> => {
  const customerId = req.user?.id;
  if (!customerId) {
    res.status(401).json({ status: 'error', code: 'ERR_UNAUTHORIZED', message: 'Missing or invalid session' });
    return;
  }

  const body = req.body || {};
  const bankName = String(body.bank_name || body.bank_code || '').trim();
  const accountNumber = String(body.bank_account_number || '').trim();
  const accountHolder = String(body.bank_account_holder || body.bank_account_name || '').trim();

  if (!bankName || !accountNumber || !accountHolder) {
    badRequest(res, 'All bank profile fields are required');
    return;
  }
  if (accountNumber.length < 6 || accountNumber.length > 30 || !/^[0-9A-Za-z-]+$/.test(accountNumber)) {
    badRequest(res, 'Bank account number must be 6-30 alphanumeric characters or hyphens');
    return;
  }
  if (bankName.length > 50 || accountHolder.length > 100) {
    badRequest(res, 'Bank name or account holder name exceeds maximum allowed length');
    return;
  }
  if (!NAME_PATTERN.test(bankName) || !NAME_PATTERN.test(accountHolder)) {
    badRequest(res, 'Bank name or account holder contains invalid characters');
    return;
  }

  try {
    const { rowCount } = await db.query(
      `UPDATE users
       SET bank_code = $2,
           bank_account_number = $3,
           bank_account_name = $4,
           bank_verified = false,
           updated_at = NOW()
       WHERE id = $1
         AND role = 'customer'
         AND deleted_at IS NULL`,
      [customerId, bankName, accountNumber, accountHolder]
    );
    if (rowCount === 0) {
      res.status(404).json({ status: 'error', code: 'ERR_NOT_FOUND', message: 'Customer profile not found' });
      return;
    }
    res.status(200).json({ status: 'success', message: 'Bank profile updated successfully' });
  } catch (error) {
    securityLog.error('Error in updateCustomerBankProfile:', error);
    res.status(500).json({ status: 'error', code: 'ERR_INTERNAL', message: 'Failed to update bank profile' });
  }
};
