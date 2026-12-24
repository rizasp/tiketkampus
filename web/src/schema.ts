// Bentuk data dari API. Tipe diturunkan dari skema, bukan ditulis ulang.
import * as z from "zod";

export const ticketTypeSchema = z.object({
  id: z.int().positive(),
  name: z.string(),
  price: z.int().nonnegative(), // rupiah
  left: z.int().nonnegative(),  // sisa kuota
});

export const eventSchema = z.object({
  id: z.int().positive(),
  title: z.string(),
  venue: z.string(),
  starts_at: z.iso.datetime({ offset: true }),
  // Server yang belum mengirim ketiganya tetap dapat dilayani.
  description: z.string().default(""),
  category: z.string().default(""),
  ticket_types: z.array(ticketTypeSchema).nullish()
    .transform((types) => types ?? []),
});

// Semua daftar di API v1 berbentuk { items, next }.
export const eventPageSchema = z.object({
  items: z.array(eventSchema),
  next: z.string().optional(),
});

export const ticketTypeListSchema = z.object({
  items: z.array(ticketTypeSchema),
});

export type EventPage = z.infer<typeof eventPageSchema>;
export type TicketType = z.infer<typeof ticketTypeSchema>;
export type Event = z.infer<typeof eventSchema>;
