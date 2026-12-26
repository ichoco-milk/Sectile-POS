<script lang="ts">
  import { ExternalLink, FileDown, FileUp } from '@lucide/svelte'
  import type { InvoiceAccessResponse, InvoiceCheckResponse } from '$contract'
  import { openPage } from '$shared/appWindow'
  import { formatDate } from '$shared/dates'
  import { errorText } from '$shared/i18n/errorText'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import Choice from '$shared/ui/Choice.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import {
    checkAccess,
    chooseEnvironment,
    getAccess,
    requestCertificate,
    saveCertificate,
    savePointOfSale,
    type Environment,
  } from './api'
  import ProblemMessage from './ProblemMessage.svelte'

  /** Whether the certificate can be asked for, which needs the CUIT. */
  let { hasIssuer }: { hasIssuer: boolean } = $props()

  const GUIDES: Record<Environment, string> = {
    test: 'https://www.arca.gob.ar/ws/WSASS/WSASS_manual.pdf',
    production: 'https://www.arca.gob.ar/ws/WSAA/wsaa_obtener_certificado_produccion.pdf',
  }
  const MAX_POINT_OF_SALE = 99_998

  const t = $derived(i18n.t.invoices.configure)

  let access = $state.raw<InvoiceAccessResponse>()
  let environment = $state<Environment>('test')
  let error = $state.raw<unknown>()
  let certificateError = $state.raw<unknown>()
  let pointText = $state('')
  let pointError = $state<string>()
  let checked = $state.raw<InvoiceCheckResponse>()
  let isChecking = $state(false)
  let productionDialog: ConfirmDialog
  let fileInput = $state<HTMLInputElement>()

  const current = $derived(access?.[environment])
  const isReady = $derived(current && current.certificateEndsAt !== null && current.pointOfSale > 0)
  // In the environment for tests ARCA accepts any one, and may list none.
  const isPointMissing = $derived(
    environment === 'production' &&
      checked?.problem === null &&
      !checked.pointsOfSale.includes(current?.pointOfSale ?? 0),
  )

  async function load() {
    try {
      access = await getAccess()
      environment = access.isTest ? 'test' : 'production'
      showPoint()
      error = undefined
    } catch (cause) {
      error = cause
    }
  }
  void load()

  function showPoint() {
    pointText = String(access?.[environment].pointOfSale || '')
    pointError = undefined
  }

  /** Runs what changes the access, and shows how it is then. */
  async function change(run: () => Promise<void>) {
    checked = undefined
    try {
      await run()
      error = undefined
    } catch (cause) {
      error = cause
    }
    await load()
  }

  function choose() {
    certificateError = undefined
    if (environment === 'test') void change(() => chooseEnvironment('test'))
    else productionDialog.open()
  }

  async function saveRequest() {
    try {
      const content = await requestCertificate(environment)
      const url = URL.createObjectURL(new Blob([content], { type: 'application/pkcs10' }))
      const link = document.createElement('a')
      link.href = url
      link.download = environment === 'test' ? 'pos-prueba.csr' : 'pos.csr'
      link.click()
      URL.revokeObjectURL(url)
      error = undefined
    } catch (cause) {
      error = cause
    }
  }

  async function loadCertificate({ currentTarget }: Event & { currentTarget: HTMLInputElement }) {
    const file = currentTarget.files?.[0]
    if (!file) return
    checked = undefined
    try {
      await saveCertificate(environment, await asText(file))
      certificateError = undefined
      access = await getAccess()
    } catch (cause) {
      certificateError = cause
    } finally {
      // Otherwise choosing the same file again does nothing.
      currentTarget.value = ''
    }
  }

  /** The file is a text, but some programs turn it into another one that is not. */
  async function asText(file: File): Promise<string> {
    const bytes = new Uint8Array(await file.arrayBuffer())
    const SEQUENCE = 0x30
    if (bytes[0] !== SEQUENCE) return new TextDecoder().decode(bytes)
    const base64 = btoa(String.fromCharCode(...bytes))
    return `-----BEGIN CERTIFICATE-----\n${base64.replace(/(.{64})/g, '$1\n')}\n-----END CERTIFICATE-----\n`
  }

  async function savePoint() {
    checked = undefined
    const point = Number(pointText)
    if (!Number.isInteger(point) || point < 1 || point > MAX_POINT_OF_SALE) {
      pointError = t.invalidPoint
      return
    }
    try {
      await savePointOfSale(environment, point)
      pointError = undefined
      access = await getAccess()
    } catch (cause) {
      pointError = errorText(cause)
    }
  }

  async function check() {
    if (isChecking) return
    isChecking = true
    checked = undefined
    error = undefined
    try {
      checked = await checkAccess(environment)
    } catch (cause) {
      error = cause
    } finally {
      isChecking = false
    }
  }
</script>

{#snippet step(number: number, text: string)}
  <p class="flex gap-3">
    <span class="w-4 shrink-0 font-bold text-accent">{number}.</span>
    <span>{text}</span>
  </p>
{/snippet}

<section class="flex flex-col gap-4 rounded-xl bg-surface p-5 shadow-card">
  <h2 class="text-lg font-bold">{t.connection}</h2>
  <p class="text-ink-muted">{t.connectionExplanation}</p>
  {#if !hasIssuer}
    <p class="font-semibold">{t.saveFirst}</p>
  {:else if access && current}
    <Choice
      label={t.environment}
      options={[
        { value: 'test', label: t.environments.test },
        { value: 'production', label: t.environments.production },
      ]}
      bind:value={environment}
      onchange={choose}
      hint={environment === 'test' ? t.testExplanation : t.productionExplanation}
    />

    {@render step(1, t.steps.request)}
    <div class="pl-7"><Button Icon={FileDown} label={t.saveRequest} onclick={saveRequest} /></div>

    {@render step(2, t.steps.upload[environment])}
    <div class="pl-7"><Button Icon={ExternalLink} label={t.guide} onclick={() => openPage(GUIDES[environment])} /></div>

    {@render step(3, t.steps.certificate)}
    <div class="flex flex-wrap items-center gap-4 pl-7">
      <Button Icon={FileUp} label={t.loadCertificate} onclick={() => fileInput?.click()} />
      {#if current.certificateEndsAt}
        <span role="status">{t.certificateUntil(formatDate(current.certificateEndsAt))}</span>
      {/if}
      <input
        bind:this={fileInput}
        type="file"
        accept=".crt,.pem,.cer,.txt"
        hidden
        aria-label={t.loadCertificate}
        onchange={loadCertificate}
      />
    </div>
    {#if certificateError}<div class="pl-7"><ErrorMessage error={certificateError} /></div>{/if}

    {@render step(4, t.steps.point[environment])}
    <div class="max-w-60 pl-7">
      <TextField label={t.point} numeric bind:value={pointText} error={pointError} onchange={savePoint} />
    </div>

    {@render step(5, t.steps.check)}
    <div class="flex flex-col items-start gap-3 pl-7">
      <Button label={t.check} disabled={!isReady} onclick={check} />
      <div role="status">
        {#if isChecking}
          <p class="text-ink-muted">{t.checking}</p>
        {:else if checked?.problem}
          <ProblemMessage problem={checked.problem} />
        {:else if checked && isPointMissing}
          <p class="font-semibold text-danger">{t.pointMissing(current.pointOfSale, checked.pointsOfSale.join(', '))}</p>
        {:else if checked}
          <p class="font-semibold text-accent">{t.works}</p>
        {/if}
      </div>
    </div>
  {/if}
  {#if error}<ErrorMessage {error} onretry={access ? undefined : load} />{/if}
</section>

<ConfirmDialog
  bind:this={productionDialog}
  danger={false}
  question={t.productionQuestion}
  warning={t.productionWarning}
  confirmLabel={t.productionConfirm}
  action={() => chooseEnvironment('production')}
  onsuccess={load}
  onclose={load}
/>
