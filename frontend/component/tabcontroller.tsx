import { getCurrentLocation } from 'f61ui/browserutils';
import * as React from 'react';

export interface Tab {
	url: string;
	title: string;
}

interface TabControllerProps {
	tabs: Tab[];
	children: React.ReactNode;
}

export class TabController extends React.Component<TabControllerProps, {}> {
	render() {
		const currentLoc = getCurrentLocation();

		return (
			<div>
				<ul className="nav nav-tabs mb-3" role="tablist">
					{this.props.tabs.map((tab) => (
						<li role="presentation" className="nav-item">
							<a
								href={tab.url}
								className={'nav-link ' + (tab.url === currentLoc ? 'active' : '')}>
								{tab.title}
							</a>
						</li>
					))}
				</ul>
				<div className="tab-content">{this.props.children}</div>
			</div>
		);
	}
}
