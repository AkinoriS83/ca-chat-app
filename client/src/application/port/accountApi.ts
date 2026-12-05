import type { DisplayLanguage, Profile, ProfileChanges } from '../model'
import type { CommandResult, Failed, Rejected } from './authApi'

/** 本人の連絡先の取得の結果(ADR-046)。 */
export type OwnContactResult = { kind: 'loaded'; contact: string } | Rejected | Failed

/** プロフィールの保存の結果(ADR-049)。profile は、保存の後の、本人のプロフィールである。 */
export type ProfileSaveResult = { kind: 'saved'; profile: Profile } | Rejected | Failed

/**
 * 本人のアカウントの操作(本人の連絡先、秘密の変更、連絡先の変更の申し込みと完了、プロフィールの保存)。どれも、認証を要する。
 * sessionId は、ログイン状態の識別子である(ADR-014)。対象の利用者を指定する引数は、持たない(SC-31)。
 */
export interface AccountApi {
  ownContact(sessionId: string): Promise<OwnContactResult>
  changeSecret(sessionId: string, currentSecret: string, secret: string): Promise<CommandResult>
  /** displayLanguage の扱いは、AuthApi.requestSignup と同じである(ADR-027)。 */
  requestContactChange(sessionId: string, currentSecret: string, contact: string, displayLanguage: DisplayLanguage): Promise<CommandResult>
  /** credential は、案内に含まれる、変更の資格である。 */
  completeContactChange(sessionId: string, credential: string): Promise<CommandResult>
  /** 本人のプロフィールの、changes が持つ項目だけを置き換える(C-43)。入力は、検証せず、整えずに送る。 */
  saveProfile(sessionId: string, changes: ProfileChanges): Promise<ProfileSaveResult>
}
