import { useTranslation } from '../../i18n/i18nContext'
import { formatDateTime } from '../../lib/format'

// Backup origin banner — driven by the .nimbus_backup_meta.json sidecar
export default function SnapshotMetaBanner({ snapshotMeta }) {
  const { t, language } = useTranslation()
  return (
    <div style={{
      marginTop: '20px',
      padding: '10px 14px',
      border: '1px solid color-mix(in srgb, var(--nc-accent) 35%, var(--nc-border))',
      backgroundColor: 'color-mix(in srgb, var(--nc-accent) 8%, var(--nc-panel-head))',
      borderRadius: '8px',
      fontSize: '13px',
      color: 'var(--nc-text)',
      display: 'grid',
      gridTemplateColumns: 'auto 1fr',
      columnGap: '12px',
      rowGap: '4px'
    }}>
      <strong>{t('metaOriginalPath')}</strong>
      <span style={{fontFamily: 'monospace'}}>{snapshotMeta.original_path || '—'}</span>
      <strong>{t('metaHostname')}</strong>
      <span>{snapshotMeta.hostname || '—'}{snapshotMeta.os ? ` (${snapshotMeta.os})` : ''}{snapshotMeta.vss_used ? ' · VSS' : ''}</span>
      <strong>{t('metaBackupTime')}</strong>
      <span>{formatDateTime(snapshotMeta.backup_time, language)}{snapshotMeta.client_version ? ` · ${t('metaClientVersion').replace('{v}', snapshotMeta.client_version)}` : ''}</span>
    </div>
  )
}
