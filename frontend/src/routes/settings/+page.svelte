<script lang="ts">
    import { goto } from '$app/navigation';
    import { settingsStore } from '#lib/stores/settings.svelte.js';

    // Redirect to home and open the settings modal
    settingsStore.show();
    goto('/');
</script>
