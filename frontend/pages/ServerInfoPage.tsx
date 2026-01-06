import CheckLg from 'bootstrap-icons/icons/check-lg.svg';
import ExclamationTriangleFill from 'bootstrap-icons/icons/exclamation-triangle-fill.svg';
import Fire from 'bootstrap-icons/icons/fire.svg';
import { DocUrlLatest } from 'component/doclink';
import {
	changeSensitivity,
	getMaxSensitivityFromLocalStorage,
	Sensitivity,
	sensitivityLabel,
} from 'component/sensitivity';
import {
	DangerLabel,
	Panel,
	SuccessLabel,
	tableClassStripedHover,
	WarningLabel,
} from 'f61ui/component/bootstrap';
import { bytesToHumanReadable } from 'f61ui/component/bytesformatter';
import { CommandLink } from 'f61ui/component/CommandButton';
import { Dropdown } from 'f61ui/component/dropdown';
import { Info } from 'f61ui/component/info';
import { Result } from 'f61ui/component/result';
import { Timestamp } from 'f61ui/component/timestamp';
import { unrecognizedValue } from 'f61ui/utils';
import {
	mountsURL,
	nodesURL,
	replicationPoliciesURL,
	scheduledJobsURL,
	subsystemsURL,
	volumesIntegrityURL,
	volumesReplicationURL,
	volumesSmartURL,
	volumesURL,
} from 'generated/frontend_uiroutes';
import { NodeCheckForUpdates } from 'generated/stoserver/stoservertypes_commands';
import { getHealth, getServerInfo } from 'generated/stoserver/stoservertypes_endpoints';
import {
	DocRef,
	Health,
	HealthKind,
	HealthStatus,
	ServerInfo,
} from 'generated/stoserver/stoservertypes_types';
import { AdminLayout } from 'layout/AdminLayout';
import * as React from 'react';

interface ServerInfoPageState {
	serverInfo: Result<ServerInfo>;
	health: Result<Health>;
	currSens: Sensitivity;
}

export default class ServerInfoPage extends React.Component<{}, ServerInfoPageState> {
	state: ServerInfoPageState = {
		serverInfo: new Result<ServerInfo>((_) => {
			this.setState({ serverInfo: _ });
		}),
		health: new Result<Health>((_) => {
			this.setState({ health: _ });
		}),
		currSens: getMaxSensitivityFromLocalStorage(),
	};

	componentDidMount() {
		this.fetchData();
	}

	componentWillReceiveProps() {
		this.fetchData();
	}

	render() {
		return (
			<AdminLayout title="Health &amp; server info" breadcrumbs={[]}>
				<Panel
					heading={
						<div>
							Health &nbsp;
							<Info text="Worst health status propagates from the depth of the hierarchy to the top level. I.e. if 'Varasto' is green, all is perfect!" />
						</div>
					}>
					{this.renderHealth()}
				</Panel>
				<Panel
					heading={
						<div className="d-flex align-items-center gap-2">
							<span>Server info</span>
							<Dropdown>
								<CommandLink command={NodeCheckForUpdates()} />
							</Dropdown>
						</div>
					}>
					{this.renderInfo()}
				</Panel>
				<Panel heading="Sensitivity">{this.renderSensitivitySelector()}</Panel>
			</AdminLayout>
		);
	}

	private renderInfo() {
		const [serverInfo, loadingOrError] = this.state.serverInfo.unwrap();

		interface Item {
			h: string;
			t: React.ReactNode;
		}

		const items: Item[] = serverInfo
			? [
					{ h: 'Varasto version', t: serverInfo.AppVersion },
					{ h: 'Varasto uptime', t: <Timestamp ts={serverInfo.StartedAt} /> },
					{ h: 'Varasto installed', t: <Timestamp ts={serverInfo.InstalledAt} /> },
					{ h: 'Database size', t: bytesToHumanReadable(serverInfo.DatabaseSize) },
					{ h: 'Go version', t: serverInfo.GoVersion },
					{
						h: 'Server OS / arch',
						t: `${serverInfo.ServerOs} / ${serverInfo.ServerArch}`,
					},
					{ h: 'Process ID', t: serverInfo.ProcessId },
					{ h: 'CPU cores', t: serverInfo.CpuCount.toString() },
					{ h: 'Goroutines', t: serverInfo.Goroutines.toString() },
					{ h: 'Heap memory', t: bytesToHumanReadable(serverInfo.HeapBytes) },
			  ]
			: [];

		return (
			<table className={tableClassStripedHover}>
				<tbody>
					{items.map((item) => (
						<tr key={item.h}>
							<th>{item.h}</th>
							<td>{item.t}</td>
						</tr>
					))}
				</tbody>
				{loadingOrError && (
					<tfoot>
						<tr>
							<td colSpan={99}>{loadingOrError}</td>
						</tr>
					</tfoot>
				)}
			</table>
		);
	}

	private renderHealth() {
		const [health, loadingOrError] = this.state.health.unwrap();

		const rows: JSX.Element[] = [];

		const pushHealthNodeAsRow = (node: Health, indentLevel: number) => {
			rows.push(
				<tr>
					<td>{healthStatusToIcon(node.Health)}</td>
					<td style={{ paddingLeft: indentLevel * 32 + 'px' }}>
						{node.Kind ? (
							<a href={healthKindToLink(node.Kind)}>{node.Title}</a>
						) : (
							node.Title
						)}
					</td>
					<td>{node.Details}</td>
				</tr>,
			);

			node.Children.forEach((childHealth) => {
				pushHealthNodeAsRow(childHealth, indentLevel + 1);
			});
		};

		if (health) {
			pushHealthNodeAsRow(health, 0);
		}

		return (
			<table className={tableClassStripedHover}>
				<thead>
					<tr>
						<th />
						<th>Title</th>
						<th>Details</th>
					</tr>
				</thead>
				<tbody>{rows}</tbody>
				{loadingOrError && (
					<tfoot>
						<tr>
							<td colSpan={99}>{loadingOrError}</td>
						</tr>
					</tfoot>
				)}
			</table>
		);
	}

	private renderSensitivitySelector() {
		const sensitivityRadioChange = (e: React.ChangeEvent<HTMLInputElement>) => {
			changeSensitivity(+e.target.value);
			this.setState({ currSens: getMaxSensitivityFromLocalStorage() });
		};

		const oneSensitivityRadio = (sens: Sensitivity) => (
			<div key={sens}>
				<label>
					<input
						type="radio"
						name="changeSensitivityRadio"
						onChange={sensitivityRadioChange}
						value={sens}
						checked={sens === this.state.currSens}
					/>{' '}
					{sensitivityLabel(sens)}
				</label>
			</div>
		);

		return (
			<div>
				{oneSensitivityRadio(Sensitivity.FamilyFriendly)}
				{oneSensitivityRadio(Sensitivity.Sensitive)}
				{oneSensitivityRadio(Sensitivity.MyEyesOnly)}
			</div>
		);
	}

	private fetchData() {
		this.state.serverInfo.load(() => getServerInfo());
		this.state.health.load(() => getHealth());
	}
}

function healthStatusToIcon(health: HealthStatus): JSX.Element {
	switch (health) {
		case HealthStatus.Fail:
			return (
				<DangerLabel>
					<Fire />
				</DangerLabel>
			);
		case HealthStatus.Warn:
			return (
				<WarningLabel>
					<ExclamationTriangleFill />
				</WarningLabel>
			);
		case HealthStatus.Pass:
			return (
				<SuccessLabel>
					<CheckLg />
				</SuccessLabel>
			);
		default:
			throw unrecognizedValue(health);
	}
}

function healthKindToLink(kind: HealthKind): string {
	switch (kind) {
		case HealthKind.VolumeReplication:
			return volumesReplicationURL();
		case HealthKind.Smart:
			return volumesSmartURL();
		case HealthKind.Volume:
			return volumesURL();
		case HealthKind.Mount:
			return mountsURL();
		case HealthKind.TlsCertificate:
			return nodesURL();
		case HealthKind.ReplicationPolicies:
			return replicationPoliciesURL();
		case HealthKind.ScheduledJobs:
			return scheduledJobsURL();
		case HealthKind.VolumeIntegrity:
			return volumesIntegrityURL();
		case HealthKind.Subsystems:
			return subsystemsURL();
		case HealthKind.SoftwareUpdates:
			return DocUrlLatest(DocRef.DocsInstallUpdateIndexMd);
		default:
			throw unrecognizedValue(kind);
	}
}
