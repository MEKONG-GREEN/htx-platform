import { Injectable } from '@nestjs/common';
import { HealthRepository } from './health.repository.js';

@Injectable()
export class HealthService {
  constructor(private readonly repo: HealthRepository) {}

  async check(): Promise<{ status: 'ok' | 'degraded'; db: boolean }> {
    const db = await this.repo.pingDb();
    return { status: db ? 'ok' : 'degraded', db };
  }
}
