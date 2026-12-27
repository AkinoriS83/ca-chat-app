import type { Result } from './types';

// RESPONSE_TIMEOUT_MS は、応答を待つ時間(CMN-08)。
export const RESPONSE_TIMEOUT_MS = 10_000;

// Outcome は、応答を待つ時間を含めた、要求の結果。
export type Outcome<T> = Result<T> | { kind: 'timeout' };

// withTimeout は、要求の結果を、応答を待つ時間のうちに限って、返す。
// 時間の後に届いた結果は、成功であっても、捨てる(CMN-08)。
export function withTimeout<T>(request: Promise<Result<T>>): Promise<Outcome<T>> {
  return new Promise((resolve) => {
    const timer = setTimeout(() => resolve({ kind: 'timeout' }), RESPONSE_TIMEOUT_MS);
    request.then(
      (result) => {
        clearTimeout(timer);
        resolve(result);
      },
      () => {
        // 通信は、結果を、値で返す約束である。例外は、失敗として扱う。
        clearTimeout(timer);
        resolve({ kind: 'failed' });
      },
    );
  });
}

// Notice は、完了しなかった操作について、画面が示すこと。文言は、表示(ui/)が持つ。
export type Notice =
  | 'unknownUser'
  | 'partnerIsSelf'
  | 'partnerNotFound'
  | 'conversationNotFound'
  | 'bodyInvalidChar'
  | 'bodyTooLong'
  | 'bodyEmpty'
  | 'sendRejected'
  | 'historyRejected'
  | 'incomplete';

// Operation は、利用者の操作から送る要求の種類。
export type Operation = 'find' | 'send' | 'history';

// noticeFor は、成功でない結果から、示すことを決める。
// 定めのない符号、失敗、応答を待つ時間、到達できない場合は、操作を完了できなかったことを示す(CMN-07〜10)。
export function noticeFor(operation: Operation, outcome: Outcome<unknown>): Notice {
  if (outcome.kind !== 'rejected') return 'incomplete';
  switch (outcome.code) {
    case 'unknown_user':
      return 'unknownUser';
    case 'partner_is_self':
      return 'partnerIsSelf';
    case 'not_found':
      return operation === 'find' ? 'partnerNotFound' : 'conversationNotFound';
    case 'body_invalid_char':
      return 'bodyInvalidChar';
    case 'body_too_long':
      return 'bodyTooLong';
    case 'body_empty':
      return 'bodyEmpty';
    case 'invalid_input':
      if (operation === 'send') return 'sendRejected';
      if (operation === 'history') return 'historyRejected';
      return 'incomplete';
    default:
      return 'incomplete';
  }
}
