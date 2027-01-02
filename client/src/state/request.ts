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

// Completed は、完了した要求の結果。拒否を含む。
export type Completed<T> = { kind: 'ok'; value: T } | { kind: 'rejected'; code: string };

// isCompleted は、完了した結果かを返す。失敗、到達できない場合、応答を待つ時間が過ぎた場合は、完了していない(CMN-07〜09)。
export function isCompleted<T>(outcome: Outcome<T>): outcome is Completed<T> {
  return outcome.kind === 'ok' || outcome.kind === 'rejected';
}

// isLoginRequired は、ログイン状態を確かめられないことによる拒否(AUTH-03)かを返す。
export function isLoginRequired(outcome: Outcome<unknown>): boolean {
  return outcome.kind === 'rejected' && outcome.code === 'login_required';
}

// Ask は、要求の結果を、handle に渡す。
export type Ask = <T>(request: Promise<Result<T>>, handle: (outcome: Outcome<T>) => void) => void;

// Requests は、1回のログインの間の、要求の結果の受け取り。
export interface Requests {
  ask: Ask;
  // 応答を待っている要求の結果を、捨てる(AUTH-26)。
  close(): void;
}

// createRequests は、要求の結果を受け取る仕組みを作る。捨てた後の結果は、渡さない。ログイン状態を確かめられないことによる
// 拒否(AUTH-03)も、渡さずに、onLoginRequired を呼ぶ。
export function createRequests(onLoginRequired: () => void): Requests {
  let closed = false;
  return {
    ask(request, handle) {
      void withTimeout(request).then((outcome) => {
        if (closed) return;
        if (isLoginRequired(outcome)) onLoginRequired();
        else handle(outcome);
      });
    },
    close() {
      closed = true;
    },
  };
}

// Notice は、完了しなかった操作について、画面が示すこと。文言は、表示(ui/)が持つ。
export type Notice =
  | 'contactInvalid'
  | 'loginRejected'
  | 'loginFailed'
  | 'tryLater'
  | 'confirmationInvalid'
  | 'handleTaken'
  | 'resetInvalid'
  | 'secretTooShort'
  | 'secretTooLong'
  | 'secretUnchanged'
  | 'currentSecretWrong'
  | 'changeRejected'
  | 'profileRejected'
  | 'contactChangeRejected'
  | 'contactChangeInvalid'
  | 'partnerIsSelf'
  | 'partnerNotFound'
  | 'conversationNotFound'
  | 'bodyInvalidChar'
  | 'bodyTooLong'
  | 'bodyEmpty'
  | 'sendRejected'
  | 'sendBlocking'
  | 'historyRejected'
  | 'blockRejected'
  | 'notBlocking'
  | 'incomplete';

// Operation は、利用者の操作から送る要求の種類。
export type Operation =
  | 'apply'
  | 'register'
  | 'login'
  | 'logout'
  | 'completeReset'
  | 'changeSecret'
  | 'editProfile'
  | 'applyContactChange'
  | 'confirmContactChange'
  | 'find'
  | 'send'
  | 'history'
  | 'block'
  | 'unblock';

// noticeFor は、成功でない結果から、示すことを決める。
// 定めのない符号、失敗、応答を待つ時間、到達できない場合は、操作を完了できなかったことを示す(CMN-07〜10)。
export function noticeFor(operation: Operation, outcome: Outcome<unknown>): Notice {
  if (outcome.kind !== 'rejected') return 'incomplete';
  switch (outcome.code) {
    case 'rate_limited':
    case 'login_blocked':
    case 'change_blocked':
      return 'tryLater';
    case 'login_failed':
      return 'loginFailed';
    case 'confirmation_invalid':
      return 'confirmationInvalid';
    case 'handle_taken':
      return 'handleTaken';
    case 'reset_invalid':
      return 'resetInvalid';
    case 'secret_too_short':
      return 'secretTooShort';
    case 'secret_too_long':
      return 'secretTooLong';
    case 'secret_unchanged':
      return 'secretUnchanged';
    case 'current_secret_wrong':
      return 'currentSecretWrong';
    case 'contact_invalid':
      return 'contactInvalid';
    case 'contact_change_invalid':
      return 'contactChangeInvalid';
    case 'partner_is_self':
      return 'partnerIsSelf';
    case 'not_found':
      return notFoundNotice(operation);
    case 'body_invalid_char':
      return 'bodyInvalidChar';
    case 'body_too_long':
      return 'bodyTooLong';
    case 'body_empty':
      return 'bodyEmpty';
    case 'blocking':
      return 'sendBlocking';
    case 'send_refused':
      return 'sendRejected';
    case 'invalid_input':
      return invalidInputNotice(operation);
    default:
      return 'incomplete';
  }
}

// notFoundNotice は、見つからないことを示す拒否について、操作ごとに、示すことを決める。
function notFoundNotice(operation: Operation): Notice {
  switch (operation) {
    case 'find':
    case 'block':
      return 'partnerNotFound';
    case 'unblock':
      return 'notBlocking';
    default:
      return 'conversationNotFound';
  }
}

// invalidInputNotice は、入力が正しくないことを示す拒否について、操作ごとに、示すことを決める。
function invalidInputNotice(operation: Operation): Notice {
  switch (operation) {
    case 'apply':
      return 'contactInvalid';
    case 'login':
      return 'loginRejected';
    case 'changeSecret':
      return 'changeRejected';
    case 'editProfile':
      return 'profileRejected';
    case 'applyContactChange':
      return 'contactChangeRejected';
    case 'send':
      return 'sendRejected';
    case 'history':
      return 'historyRejected';
    case 'block':
      return 'blockRejected';
    default:
      return 'incomplete';
  }
}
