import CardList from 'bootstrap-icons/icons/card-list.svg';
import Search from 'bootstrap-icons/icons/search.svg';
import { thousandSeparate } from 'component/numberformatter';
import { RefreshButton } from 'component/refreshbutton';
import {
	DangerLabel,
	DefaultLabel,
	SuccessLabel,
	tableClassStripedHover,
	WarningLabel,
} from 'f61ui/component/bootstrap';
import { bytesToHumanReadable } from 'f61ui/component/bytesformatter';
import { CommandLink } from 'f61ui/component/CommandButton';
import { Dropdown } from 'f61ui/component/dropdown';
import { ProgressBar } from 'f61ui/component/progressbar';
import { Timestamp } from 'f61ui/component/timestamp';
import { formatDistance2, unrecognizedValue } from 'f61ui/utils';
import { volumesIntegrityJobURL } from 'generated/frontend_uiroutes';
import {
	IntegrityverificationjobClearProblems,
	IntegrityverificationjobResume,
	IntegrityverificationjobStop,
	VolumeDeleteBlob,
	VolumeVerifyIntegrity,
} from 'generated/stoserver/stoservertypes_commands';
import {
	IntegrityVerificationJob,
	Volume,
	VolumeMount,
	VolumeTechnology,
} from 'generated/stoserver/stoservertypes_types';
import * as React from 'react';

interface IntegrityVerificationJobsViewProps {
	volumes: Volume[];
	jobs: IntegrityVerificationJob[];
	mounts: VolumeMount[];
	refresh: () => void;
}

interface IntegrityVerificationJobsViewState {
	ivHistoricalJobsForVolumeUuid?: string;
}

export default class IntegrityVerificationJobsView extends React.Component<
	IntegrityVerificationJobsViewProps,
	IntegrityVerificationJobsViewState
> {
	state: IntegrityVerificationJobsViewState = {};

	render() {
		return (
			<div>
				<RefreshButton
					refresh={() => {
						this.props.refresh();
					}}
				/>
				{this.renderTable()}
				<RefreshButton
					refresh={() => {
						this.props.refresh();
					}}
				/>
			</div>
		);
	}

	renderTable() {
		const rows: JSX.Element[] = [];

		for (const vol of this.props.volumes) {
			const jobs = this.props.jobs
				.filter((job) => job.VolumeId === vol.Id)
				.sort((a, b) => (a.Created < b.Created ? -1 : 1))
				.reverse();

			rows.push(this.row(vol, jobs[0], true, false));

			if (this.state.ivHistoricalJobsForVolumeUuid === vol.Uuid) {
				const historicalJobs = jobs.slice(1); // can be empty

				for (const [index, historicalJob] of historicalJobs.entries()) {
					rows.push(
						this.row(vol, historicalJob, false, index === historicalJobs.length - 1),
					);
				}
			}
		}

		return (
			<table className={tableClassStripedHover}>
				<thead>
					<tr>
						<th></th>
						<th>Volume</th>
						<th>
							{this.state.ivHistoricalJobsForVolumeUuid ? 'Scanned' : 'Last scan'}
						</th>
						<th>Age</th>
						<th>Runtime</th>
						<th>Size</th>
						<th></th>
						<th style={{ width: '1%' }} />
					</tr>
				</thead>
				<tbody>{rows}</tbody>
			</table>
		);
	}

	private row(
		vol: Volume,
		job: IntegrityVerificationJob | undefined,
		isLatestJob: boolean,
		isLastHistoricalJob: boolean,
	) {
		const rowKey = vol.Uuid + (job ? '-' + job.Id : '');

		if (!job) {
			// FIXME: does not include volume online check. bug due to missing DRY
			return (
				<tr key={rowKey}>
					<td>{isLatestJob && volumeTechnologyBadge(vol.Technology)}</td>
					<td>{isLatestJob && vol.Label}</td>
					<td>
						<span className="text-muted">(Never scanned)</span>
					</td>
					<td></td>
					<td></td>
					<td>{bytesToHumanReadable(vol.BlobSizeTotal)}</td>
					<td></td>
					<td>
						{' '}
						<Dropdown>
							<CommandLink
								command={VolumeVerifyIntegrity(vol.Id, {
									disambiguation: vol.Label,
								})}
							/>
						</Dropdown>
					</td>
				</tr>
			);
		}

		const completed = job.Completed;
		const nowOrCompleted: Date = completed ? new Date(completed) : new Date();
		const runtimeSeconds = (nowOrCompleted.getTime() - new Date(job.Created).getTime()) / 1000;
		const bytesPerSecond = runtimeSeconds > 0 ? job.BytesScanned / runtimeSeconds : 0;

		// we used to have start job only when there are no incomplete jobs, but that was not wise.
		// suppose we have old incomplete job from year ago with progress at 75 %.
		// new blobs have come within the year. if we didn't create new job but resumed the last 25 % we'd miss 75 % of
		// blobs created within this year.
		const startJob = (
			<CommandLink
				command={VolumeVerifyIntegrity(vol.Id, {
					disambiguation: vol.Label,
				})}
			/>
		);

		const nextSampleBatch = job.SampleSpecification !== null && (
			<CommandLink
				command={IntegrityverificationjobResume(job.Id, true, {
					disambiguation: `${vol.Label}, next sample batch`,
				})}
			/>
		);

		const deleteBlob = (
			<CommandLink
				command={VolumeDeleteBlob(vol.Id, {
					disambiguation: vol.Label,
				})}
			/>
		);

		const volumeMounted = this.props.mounts.some((m) => m.Volume === vol.Id && m.Online);

		return (
			<tr key={rowKey}>
				<td title={job.Id}>{isLatestJob && volumeTechnologyBadge(vol.Technology)}</td>
				<td>
					{isLatestJob ? (
						volumeMounted ? (
							vol.Label
						) : (
							<s className="text-muted" title="Volume not online">
								{vol.Label}
							</s>
						)
					) : (
						<span className="text-muted">{isLastHistoricalJob ? '└──' : '├──'}</span>
					)}
				</td>
				<td style={{ width: '25%' }}>
					<a
						href={volumesIntegrityJobURL({ id: job.Id })}
						style={isLatestJob && job.Overdue ? { opacity: 0.4 } : undefined}>
						{jobStatus(job)}
					</a>{' '}
					{job.SampleSpecification !== null && (
						<span
							role="img"
							aria-label={`Sampling mask ${job.SampleSpecification}`}
							title={`Sampling mask: ${
								job.SampleSpecification
							}; volume size: ${bytesToHumanReadable(vol.BlobSizeTotal)}`}>
							🎯
						</span>
					)}
				</td>
				<td>{completed && <Timestamp ts={completed} />}</td>
				<td title={bytesToHumanReadable(bytesPerSecond) + '/s'} className="text-muted">
					{completed && isLatestJob ? (
						formatDistance2(job.Created, completed)
					) : !completed ? (
						<span>
							started <Timestamp ts={job.Created} />
						</span>
					) : null}
				</td>
				<td className="text-muted">
					{`Scanned ${bytesToHumanReadable(job.BytesScanned)}`}
				</td>
				<td title={'Error count: ' + thousandSeparate(job.ErrorsFound)}>
					<span title={JSON.stringify(job.Issues)}>
						<CardList />
					</span>
					&nbsp;
					{isLatestJob && (
						<button
							type="button"
							className="btn btn-link p-0"
							title="View historical jobs"
							aria-label="View historical jobs"
							onClick={() => {
								this.toggleHistoricalJobs(vol.Uuid);
							}}>
							<Search />
						</button>
					)}
				</td>
				<td>
					{completed && (
						<Dropdown>
							{nextSampleBatch}
							{startJob}
							{deleteBlob}
							{job.ErrorsFound > 0 && (
								<CommandLink
									command={IntegrityverificationjobClearProblems(job.Id)}
								/>
							)}
						</Dropdown>
					)}
					{!completed && (
						<Dropdown>
							<CommandLink command={IntegrityverificationjobResume(job.Id, false)} />
							{nextSampleBatch}
							<CommandLink command={IntegrityverificationjobStop(job.Id)} />
							{startJob}
							{deleteBlob}
						</Dropdown>
					)}
				</td>
			</tr>
		);
	}

	private toggleHistoricalJobs(volUuid: string) {
		const currentlySelected = this.state.ivHistoricalJobsForVolumeUuid === volUuid;

		if (currentlySelected) {
			this.setState({ ivHistoricalJobsForVolumeUuid: undefined });
		} else {
			this.setState({ ivHistoricalJobsForVolumeUuid: volUuid });
		}
	}
}

/*
	stopped = !isCompleted AND !running
	running = !isCompleted AND running
	pass = isCompleted AND errors == 0
	fail = isCompleted AND errors > 0
*/
function jobStatus(job: IntegrityVerificationJob): React.ReactNode {
	const completed = job.Completed;

	const anyErrors = job.ErrorsFound > 0;

	if (completed === null) {
		if (!job.Running) {
			return <WarningLabel>Stopped</WarningLabel>;
		}

		// since the blobref is a SHA256, and its properties is uniform random distribution,
		// and since our b-tree based database table scans are alphabetical order, we
		// can deduce progress of scan by just looking at four first hexits:
		//
		// 0000 =>   0 %
		// 8000 =>  50 %
		// ffff => 100 %
		const lastCompletedBlobRefFourFirstHexits = job.LastCompletedBlobRef.substr(0, 4);

		const progress = (parseInt(lastCompletedBlobRefFourFirstHexits, 16) / 65535) * 100;

		return <ProgressBar progress={progress} colour={anyErrors ? 'danger' : undefined} />;
	}

	if (anyErrors) {
		return <DangerLabel>FAIL</DangerLabel>;
	}

	return <SuccessLabel>PASS</SuccessLabel>;
}

export function volumeTechnologyBadge(tech: VolumeTechnology) {
	switch (tech) {
		case VolumeTechnology.DiskHdd:
			return <DefaultLabel>HDD</DefaultLabel>;
		case VolumeTechnology.DiskSsd:
			return <DefaultLabel>SSD</DefaultLabel>;
		case VolumeTechnology.Cloud:
			return <DefaultLabel>☁</DefaultLabel>;
		default:
			throw unrecognizedValue(tech);
	}
}
