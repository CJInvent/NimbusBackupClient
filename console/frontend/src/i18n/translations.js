// The console's catalogs: one folder per language, one file per screen (docs/V4-GUI-AUDIT.md S4).
// Every key is in all three languages; i18n-audit.mjs and the render tests enforce it.
import en_about from './catalog/en/about.js'
import en_backup from './catalog/en/backup.js'
import en_common from './catalog/en/common.js'
import en_errors from './catalog/en/errors.js'
import en_frame from './catalog/en/frame.js'
import en_history from './catalog/en/history.js'
import en_jobs from './catalog/en/jobs.js'
import en_restore from './catalog/en/restore.js'
import en_setup from './catalog/en/setup.js'
import en_status from './catalog/en/status.js'
import en_symbols from './catalog/en/symbols.js'
import fr_about from './catalog/fr/about.js'
import fr_backup from './catalog/fr/backup.js'
import fr_common from './catalog/fr/common.js'
import fr_errors from './catalog/fr/errors.js'
import fr_frame from './catalog/fr/frame.js'
import fr_history from './catalog/fr/history.js'
import fr_jobs from './catalog/fr/jobs.js'
import fr_restore from './catalog/fr/restore.js'
import fr_setup from './catalog/fr/setup.js'
import fr_status from './catalog/fr/status.js'
import fr_symbols from './catalog/fr/symbols.js'
import es_about from './catalog/es/about.js'
import es_backup from './catalog/es/backup.js'
import es_common from './catalog/es/common.js'
import es_errors from './catalog/es/errors.js'
import es_frame from './catalog/es/frame.js'
import es_history from './catalog/es/history.js'
import es_jobs from './catalog/es/jobs.js'
import es_restore from './catalog/es/restore.js'
import es_setup from './catalog/es/setup.js'
import es_status from './catalog/es/status.js'
import es_symbols from './catalog/es/symbols.js'

const translations = {
  en: {
    ...en_about,
    ...en_backup,
    ...en_common,
    ...en_errors,
    ...en_frame,
    ...en_history,
    ...en_jobs,
    ...en_restore,
    ...en_setup,
    ...en_status,
    ...en_symbols,
  },
  fr: {
    ...fr_about,
    ...fr_backup,
    ...fr_common,
    ...fr_errors,
    ...fr_frame,
    ...fr_history,
    ...fr_jobs,
    ...fr_restore,
    ...fr_setup,
    ...fr_status,
    ...fr_symbols,
  },
  es: {
    ...es_about,
    ...es_backup,
    ...es_common,
    ...es_errors,
    ...es_frame,
    ...es_history,
    ...es_jobs,
    ...es_restore,
    ...es_setup,
    ...es_status,
    ...es_symbols,
  },
}

export default translations
