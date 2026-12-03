/**
 * Tiny pub/sub so any view showing a collection's contents can react when
 * items are removed from it elsewhere (collections panel, lightbox, toolbar).
 */
type RemovedHandler = (collectionId: number, paths: string[]) => void;

const handlers = new Set<RemovedHandler>();

export const collectionEvents = {
    onRemoved(handler: RemovedHandler): () => void {
        handlers.add(handler);
        return () => handlers.delete(handler);
    },
    emitRemoved(collectionId: number, paths: string[]) {
        for (const h of handlers) h(collectionId, paths);
    }
};
