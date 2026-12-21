import type {
  AttributeChanges,
  AttributeDefinition,
  AttributeModel,
  AttributeValues,
  NewAttribute,
  ValuesChange,
} from '../domain/attribute';
import type { Filter, ListType } from '../domain/filter';
import type { SavedView } from '../domain/view';

/** What the attributes and views screens need from the backend (spec 0038 §7). */
export interface AttributesApiPort {
  listDefinitions(model: AttributeModel): Promise<AttributeDefinition[]>;
  createDefinition(fields: NewAttribute): Promise<AttributeDefinition>;
  updateDefinition(id: string, version: number, changes: AttributeChanges): Promise<AttributeDefinition>;
  deleteDefinition(id: string): Promise<void>;
  /** How many contacts or conversations hold a value for it. */
  usage(id: string): Promise<number>;
  /** Saves values of a contact or a conversation; resolves with all its values after the change. */
  setValues(model: AttributeModel, id: string, change: ValuesChange): Promise<AttributeValues>;
  listViews(type: ListType): Promise<SavedView[]>;
  createView(type: ListType, name: string, filter: Filter, shared: boolean): Promise<SavedView>;
  updateView(id: string, changes: { name?: string; filter?: Filter }): Promise<SavedView>;
  deleteView(id: string): Promise<void>;
}
