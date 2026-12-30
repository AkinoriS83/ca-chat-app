// 英語の文言(LNG-05)。日本語の一覧(texts-ja.ts)と、同じことを示す。

import type { Profile } from '../chat/types';
import { formatEn } from './datetime';
import type { Texts } from './texts';

function identity({ displayName, handle }: Profile): string {
  return `${displayName} (@${handle})`;
}

export const en: Texts = {
  title: 'Chat',
  languageLabel: 'Language',
  dateTime: formatEn,

  checking: 'Loading',
  incomplete: 'The operation could not be completed.',
  retry: 'Try again',
  contact: 'Email address',
  secret: 'Password',
  loginHeading: 'Log in',
  login: 'Log in',
  applicationHeading: 'Sign up',
  apply: 'Request sign-up',
  accepted: 'We sent you an email. Open the link in it to continue signing up.',
  registerHeading: 'Continue signing up',
  newHandle: 'Handle (lowercase letters, digits, and "_"; 3 to 20 characters)',
  newDisplayName: 'Display name (up to 50 characters)',
  newSecret: 'Password (15 to 128 characters)',
  register: 'Complete sign-up',
  resetApplicationHeading: 'Reset your password',
  applyReset: 'Request a reset',
  resetAccepted: 'We sent you an email. Open the link in it to continue resetting your password.',
  resetHeading: 'Continue resetting your password',
  completeReset: 'Reset password',
  changeHeading: 'Change your password',
  changeSecret: 'Change password',
  secretChanged: 'Your password has been changed.',
  currentSecret: 'Current password',
  replacementSecret: 'New password (15 to 128 characters)',
  identity,
  loggedInAs: (me) => `Logged in as ${identity(me)}`,
  logout: 'Log out',
  partnerHandle: "Other person's handle",
  find: 'Find',
  openConversation: 'Open conversation',
  noMessages: 'No messages yet',
  loadOlder: 'Load earlier messages',
  noOlder: 'No earlier messages',
  messages: 'Messages',
  body: 'Message',
  send: 'Send',
  historyLost: 'Could not load the message history. Please open the conversation again.',

  notices: {
    contactInvalid: 'The email address is not valid',
    loginRejected: 'Could not log in',
    loginFailed: 'The email address or password is incorrect',
    tryLater: 'Please wait a while and try again',
    confirmationInvalid: 'This link is not valid. Please sign up again.',
    handleTaken: 'This handle is already taken. Please enter a different one.',
    resetInvalid: 'This link is not valid. Please request a password reset again.',
    secretTooShort: 'The new password is too short (at least 15 characters)',
    secretTooLong: 'The new password is too long (up to 128 characters)',
    secretUnchanged: 'The new password must be different from your current password',
    currentSecretWrong: 'The current password is incorrect',
    changeRejected: 'Could not change your password',
    partnerIsSelf: 'You cannot choose yourself',
    partnerNotFound: 'That person could not be found',
    conversationNotFound: 'The conversation could not be found',
    bodyInvalidChar: 'Could not send. The message contains characters that cannot be used',
    bodyTooLong: 'Could not send. The message is too long (up to 2,000 characters)',
    bodyEmpty: 'Could not send. The message is empty',
    sendRejected: 'Could not send',
    historyRejected: 'Could not load the message history',
    incomplete: 'The operation could not be completed. Please try again.',
  },
  fieldReasons: {
    too_short: 'Too short',
    too_long: 'Too long',
    invalid_char: 'Contains characters that cannot be used',
    empty: 'Please enter a value',
  },
  signInReasons: {
    loginRequired: 'You need to log in. Please log in again.',
    registered: 'Sign-up is complete. Please log in.',
    resetCompleted: 'Your password has been reset. Please log in with your new password.',
  },
};
