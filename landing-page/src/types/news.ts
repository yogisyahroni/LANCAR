export interface NewsItem {
  id: string;
  slug: string;
  title: string;
  content: string;
  image_url?: string | null;
  published_at?: string;
  created_at: string;
}
