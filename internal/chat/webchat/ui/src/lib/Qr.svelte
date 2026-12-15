<script>
  // A QR code for any text, rendered client-side so the Go binary carries no
  // QR dependency.
  import QRCode from 'qrcode';

  let { text, alt, size = 512 } = $props();

  let src = $state('');

  $effect(() => {
    if (!text) {
      src = '';
      return;
    }

    QRCode.toDataURL(text, {
      width: size,
      margin: 1,
      color: { dark: '#0f1115', light: '#ffffff' },
    })
      .then((url) => (src = url))
      .catch(() => (src = ''));
  });
</script>

{#if src}
  <img class="qr" {src} {alt} />
{/if}

<style>
  .qr {
    display: block;
    width: 100%;
    height: auto;
    border-radius: 0.5rem;
    background: #fff;
    image-rendering: pixelated;
  }
</style>
