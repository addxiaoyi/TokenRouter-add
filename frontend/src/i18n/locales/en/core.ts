import landing from './landing'
import common from './common'
import dashboard from './dashboard'
import creative from './creative'
import adminShared from './admin/shared'
import misc from './misc'
import team from './team'
import requests from './requests'
import plugins from './plugins'
import support from './support'
import monitoring from './monitoring'
import experience from './experience'
import lottery from './lottery'
import freewatch from './freewatch'
import partnerPurchase from './partnerPurchase'
import chat from './chat'
import quality from './quality'
import helaxisAuthorization from './helaxisAuthorization'
import helaxisAccount from './helaxisAccount'
import taskHistory from './taskHistory'
import apiDocs from './apiDocs'
import groupTemplates from './groupTemplates'
import permissions from './permissions'
import seo from './seo'

// core.ts assembles the initial English catalog loaded for public and user
// routes. It includes root domain dictionaries and the subset of admin
// namespaces shared by user charts and marketplace components while leaving
// administrator-only dictionaries in the deferred admin chunk.

export default {
  partnerPurchase,
  seo,
  groupTemplates,
  apiDocs,
  permissions,
  quality,
  helaxisAuthorization,
  helaxisAccount,
  taskHistory,
  chat,
  support,
  monitoring,
  experience,
  lottery,
  freewatch,
  plugins,
  requests,
  legal: {
    login: 'Log in',
    loadFailed: 'Could not load document',
    retry: 'Refresh the page to try again.',
    notFound: 'Document not found',
    notFoundDescription: 'This document does not exist or has been removed.',
    title: 'Login terms',
    empty: 'No content has been provided.',
    updatedAt: 'Updated: {date}',
    acceptedPrefix: 'I have read and agree to',
    consentRequired: 'Accept the latest terms to continue signing in.',
    disabledUntilAccepted: 'Password and quick sign-in become available after you accept.',
    viewTerms: 'View terms',
    updateNotice: 'Terms updated',
    changedNotice: 'Our terms were updated on {date}. Read the documents before continuing.',
    recently: 'a recent date',
    documents: 'Documents',
    reject: 'Decline',
    accept: 'Accept and continue',
  },
  notFoundPage: {
    description: 'The page you are looking for does not exist or has moved.',
    back: 'Go back',
    dashboard: 'Go to dashboard',
    help: 'Need help?',
    support: 'Contact Us',
  },

  localization: {
    useAsOriginal: 'Use as original',
    languageConflict: '{language} already has a translation. Which one should be the original?',
    nameRequired: 'Enter a name.',
    displayName: 'Display name',
    productName: 'Payment product name',
    fields: {
      site_name: 'Site name',
      site_title: 'Homepage title',
      site_subtitle: 'Subtitle',
      site_share_title: 'Share title',
      site_share_description: 'Share description',
    },
    original: 'Original',
    originalLanguage: 'Original language',
    chooseOriginalLanguage: 'Choose original language',
    unknownOriginal:
      'This original has no language yet. Choose its language above before editing it.',
    addTranslation: 'Add translation',
    languageCount: '{n} languages',
    needsUpdate: 'Needs update',
    dialogTitle: 'Translate · {field}',
    dialogHint:
      'Pick a language on the left. Users see the original when a translation is missing or the original has changed.',
    status: {
      translated: 'Translated',
      stale: 'Needs update',
      missing: 'Not translated',
    },
    staleNotice: 'The original changed, so this translation is hidden.',
    stillValid: 'Still fits',
    removeTranslation: 'Remove translation',
    languages: 'Languages',
    translations: 'Translations',
    originalLanguageUnset: 'Language not set',
    originalHint: 'Users see this original when their language has no usable translation.',
    reference: 'Original · {language}',
    missingHint: 'This language has no translation yet. Users see the original for now.',
    startTranslation: 'Start translating',
    emptyValue: 'Empty',
    keepOriginal: 'Keep the current original and delete that translation',
    useTranslationAsOriginal: 'Use the {language} translation as the original',
    done: 'Done',
    defaultLanguage: 'Default language',
  },
  ...landing,
  ...common,
  ...dashboard,
  ...creative,
  admin: adminShared,
  ...misc,
  ...team,
}
