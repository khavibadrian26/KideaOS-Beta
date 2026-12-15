// SPDX-License-Identifier: Apache-2.0

export const PASSWORD_POLICY_MESSAGE =
  'Kata sandi minimal 8 karakter dan harus berisi kombinasi huruf dan angka.';

export function validatePassword(password: string): string | null {
  if (typeof password !== 'string' || password.length < 8) {
    return PASSWORD_POLICY_MESSAGE;
  }
  if (!/[A-Za-z]/.test(password) || !/[0-9]/.test(password)) {
    return PASSWORD_POLICY_MESSAGE;
  }
  return null;
}
